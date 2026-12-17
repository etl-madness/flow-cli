package main

import (
	"context"
	"database/sql"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"os/user"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"encoding/json"

	"github.com/etl-madness/flowcore"
	"github.com/traefik/yaegi/interp"
)

//go:embed product_version.json
var productVersionJSON []byte

type productMetadata struct {
	Version     string `json:"version"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

var currentProductMetadata = loadProductMetadata()

func loadProductMetadata() productMetadata {
	var metadata productMetadata
	if err := json.Unmarshal(productVersionJSON, &metadata); err != nil {
		panic(fmt.Errorf("parse embedded product_version.json: %w", err))
	}

	metadata.Version = strings.TrimSpace(metadata.Version)
	metadata.Version = strings.TrimPrefix(strings.TrimPrefix(metadata.Version, "v"), "V")
	metadata.Title = strings.TrimSpace(metadata.Title)
	metadata.Description = strings.TrimSpace(metadata.Description)
	if metadata.Version == "" {
		panic("product_version.json: version is required")
	}
	if metadata.Title == "" {
		panic("product_version.json: title is required")
	}
	if metadata.Description == "" {
		panic("product_version.json: description is required")
	}

	return metadata
}

var (
	// Active database schema and table configuration (defaults from github.com/etl-madness/flow,
	// overridable at build time via -ldflags or at runtime via -tables-config / FLOW_TABLES_CONFIG).
	activeTableConfig = flowcore.DefaultTableConfig()
	pipeline_events   = activeTableConfig.Qualify(activeTableConfig.PipelineEvents)
	pipeline_runs     = activeTableConfig.Qualify(activeTableConfig.PipelineRuns)
)

func applyFlowTableConfig(cfg flowcore.TableConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	activeTableConfig = cfg
	pipeline_events = cfg.Qualify(cfg.PipelineEvents)
	pipeline_runs = cfg.Qualify(cfg.PipelineRuns)
	return nil
}

func runtimeIdentity() (string, string) {
	userName := ""
	if currentUser, err := user.Current(); err == nil && currentUser != nil {
		userName = currentUser.Username
	}
	if userName == "" {
		userName = os.Getenv("USER")
	}
	if userName == "" {
		userName = os.Getenv("USERNAME")
	}

	hostname := fqdnHostname()
	if hostname == "" {
		hostname = os.Getenv("HOSTNAME")
	}
	if hostname == "" {
		hostname = os.Getenv("COMPUTERNAME")
	}
	return userName, hostname
}

func configureExecutorOptionsPath(executor *flowcore.Executor, source string) {
	if executor == nil || strings.TrimSpace(source) == "" {
		return
	}
	executor.SetOptionsPath(source)
}

func fqdnHostname() string {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		return ""
	}
	if strings.Contains(hostname, ".") {
		return strings.TrimSuffix(hostname, ".")
	}
	if hostnames, err := net.LookupCNAME(hostname); err == nil && hostnames != "" {
		return strings.TrimSuffix(hostnames, ".")
	}
	if ip, err := net.LookupIP(hostname); err == nil && len(ip) > 0 {
		for _, value := range ip {
			if names, err := net.LookupAddr(value.String()); err == nil && len(names) > 0 {
				return strings.TrimSuffix(names[0], ".")
			}
		}
	}
	return strings.TrimSuffix(hostname, ".")
}

func resolveSecureKey(cliKey string) string {
	return resolveSecureKeyWithFile(cliKey, "")
}

func resolveSecureKeyWithFile(cliKey, keyFilePath string) string {
	if strings.TrimSpace(cliKey) != "" {
		return strings.TrimSpace(cliKey)
	}
	if strings.TrimSpace(keyFilePath) != "" {
		data, err := os.ReadFile(strings.TrimSpace(keyFilePath))
		if err == nil {
			return strings.TrimSpace(string(data))
		}
		log.Printf("[WARNING] Failed reading key file %s: %v", keyFilePath, err)
	}
	if envKey := strings.TrimSpace(os.Getenv("FLOW_SECURE_KEY")); envKey != "" {
		return envKey
	}
	if envKey := strings.TrimSpace(os.Getenv("SECURE_KEY")); envKey != "" {
		return envKey
	}
	return ""
}

func outputSystemError(msg string) {
	outputJSON(&[]flowcore.ScriptResult{{
		ScriptID:      "system",
		ReturnCode:    1,
		ResultsString: msg,
	}})
}

type runSummaryParams struct {
	RunID        string
	FilePath     string
	ConfigPath   string
	OptionsPath  string
	Status       string
	StartedAt    time.Time
	FinishedAt   time.Time
	TaskCount    int
	UserName     string
	Hostname     string
	ErrorClass   string
	ErrorMessage string
	Debug        bool
}

func recordRunSummaryToDB(ctx context.Context, logDB *sql.DB, driverType string, dbSink *DatabaseSink, p runSummaryParams) error {
	if logDB == nil {
		return nil
	}
	runID := p.RunID
	if runID == "" && dbSink != nil {
		runID, _, _, _ = dbSink.RunDetails()
		if runID == "" {
			runID = dbSink.RunID()
		}
	}
	if runID == "" {
		runID = generateRunID()
	}

	userName, hostname := p.UserName, p.Hostname
	if userName == "" || hostname == "" {
		rtUser, rtHost := runtimeIdentity()
		if userName == "" {
			userName = rtUser
		}
		if hostname == "" {
			hostname = rtHost
		}
	}

	var dbSPID int64
	var dbUser, appName, dbServer string
	if dbSink != nil {
		dbSPID, dbUser, appName = dbSink.SessionIdentity()
		dbServer = dbSink.DBServer()
	}

	finishedAt := p.FinishedAt
	if finishedAt.IsZero() {
		finishedAt = time.Now().UTC()
	}

	summary := RunSummaryRecord{
		RunID:            runID,
		FilePath:         resourceSourceLabel(p.FilePath),
		ConfigPath:       resourceSourceLabel(p.ConfigPath),
		Status:           p.Status,
		StartedAt:        p.StartedAt,
		FinishedAt:       finishedAt,
		Duration:         finishedAt.Sub(p.StartedAt),
		TaskCount:        p.TaskCount,
		UserName:         userName,
		OSUserName:       userName,
		DatabaseUserName: dbUser,
		DBUserName:       dbUser,
		DBServer:         dbServer,
		SPID:             dbSPID,
		ApplicationName:  appName,
		Hostname:         hostname,
		OptionsPath:      p.OptionsPath,
		ErrorClass:       p.ErrorClass,
		ErrorMessage:     p.ErrorMessage,
	}
	return LogRunSummaryToDB(ctx, logDB, driverType, summary, p.Debug)
}

func main() {
	if code := runCLI(); code != 0 {
		os.Exit(code)
	}
}

func runCLI() int {
	versionFlag := flag.Bool("version", false, "Show the current version of the CLI")
	encryptedFlag := flag.Bool("encrypted", false, "Indicates that config, options, or script content is encrypted and must be decrypted, or encrypts exports")
	secureKeyFlag := flag.String("secure-key", "", "Key or passphrase for decryption/encryption (falls back to FLOW_SECURE_KEY or SECURE_KEY env var)")
	keyFileFlag := flag.String("key-file", "", "Path to file containing key/passphrase for encryption/decryption (avoids exposing key in process listings)")
	verifySigFlag := flag.Bool("verify-signature", false, "Verify digital signature before decrypting or executing pipeline")
	pubKeyFlag := flag.String("public-key", "", "Public key file path for digital signature verification (RSA, ECDSA, Ed25519)")
	certFlag := flag.String("cert", "", "X.509 certificate file path for digital signature verification")
	caCertFlag := flag.String("ca-cert", "", "CA certificate file path for signature verification chain")
	keyringFlag := flag.String("keyring", "", "OpenPGP public keyring file path for signature verification")
	sigFileFlag := flag.String("signature", "", "Detached digital signature file path")

	optionsPath := flag.String("options", "", "Path to XML file containing CLI option defaults")
	filePath := flag.String("file", "scripts.xml", "Path to XML file containing scripts and databases")
	format := flag.String("format", "csv", "Output format (json,jsonpretty, text, or markdown, csv)")
	xsdPath := flag.String("xsd", "", "Path to XSD file for schema validation (optional)")
	configPath := flag.String("config", "", "Optional path to CONFIG.xml file containing variable overrides")
	validateOnly := flag.Bool("validate", false, "Validate XML schema and structure without executing pipeline")
	preflight := flag.Bool("preflight", false, "Execute preflight validation nodes only without running main pipeline flow")
	varOverrides := flag.String("vars", "", "Comma-separated key=value overrides (e.g. -vars \"TargetTable=override_table,Threshold=500\")")
	debug := flag.Bool("debug", false, "Enable console logging")
	goPath := flag.String("gopath", os.Getenv("GOPATH"), "GOPATH directory for interpreter package imports")
	xsltPath := flag.String("xslt", "", "Path to custom XSLT stylesheet (optional)")
	outFile := flag.String("out", "", "Path to output file for transformed XML (optional)")
	nodeOutputFlag := flag.Bool("node-output", false, "Log node execution output to node_output column in database pipeline_events table")
	tablesConfigFlag := flag.String("tables-config", "", "Optional path to JSON/YAML database schema & table name mapping file (or FLOW_TABLES_CONFIG)")
	printDDLFlag := flag.String("print-ddl", "", "Print CREATE TABLE DDL for the given dialect (sqlserver, postgres, mysql, sqlite, oracle) using the active table configuration, then exit")
	flag.Parse()

	tablesConfigPath := strings.TrimSpace(*tablesConfigFlag)
	if tablesConfigPath == "" {
		tablesConfigPath = strings.TrimSpace(os.Getenv("FLOW_TABLES_CONFIG"))
	}
	if tablesConfigPath != "" {
		tblCfg, err := flowcore.LoadTableConfigFile(tablesConfigPath)
		if err != nil {
			log.Printf("Error loading -tables-config %q: %v", tablesConfigPath, err) // #nosec G706 -- %q escapes control characters and newlines
			return 1
		}
		if err := applyFlowTableConfig(tblCfg); err != nil {
			log.Printf("Invalid table configuration: %v", err)
			return 1
		}
	}
	if strings.TrimSpace(*printDDLFlag) != "" {
		ddl, err := activeTableConfig.RenderDDL(*printDDLFlag)
		if err != nil {
			log.Printf("Error generating DDL for %q: %v", *printDDLFlag, err)
			return 1
		}
		fmt.Print(ddl)
		return 0
	}

	cliSetFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		cliSetFlags[f.Name] = true
	})

	var effectiveKey string
	if cliSetFlags["secure-key"] {
		log.Println("[WARNING] Passing encryption keys via the -secure-key CLI flag may expose secrets in system process listings. Consider using the FLOW_SECURE_KEY environment variable or -key-file instead.")
		effectiveKey = *secureKeyFlag
	} else {
		effectiveKey = resolveSecureKeyWithFile("", *keyFileFlag)
	}

	secOpts := SecurityOptions{
		Encrypted:       *encryptedFlag,
		SecureKey:       effectiveKey,
		VerifySignature: *verifySigFlag,
		PublicKeyPath:   *pubKeyFlag,
		CertPath:        *certFlag,
		CACertPath:      *caCertFlag,
		KeyringPath:     *keyringFlag,
		SignaturePath:   *sigFileFlag,
	}

	if *versionFlag {
		fmt.Printf("%s version %s\n%s\n", currentProductMetadata.Title, currentProductMetadata.Version, currentProductMetadata.Description)
		return 0
	}
	// Apply XML load file options if specified
	if *optionsPath != "" {
		optSecOpts := secOpts
		optSecOpts.SignaturePath = "" // Explicit -signature flag applies to pipeline file
		if err := applyXMLOptionsVerified(*optionsPath, optSecOpts); err != nil {
			outputSystemError(fmt.Sprintf("Error applying load XML: %v", err))
			return 1
		}
		// Refresh key and security options according to CLI > XML > Environment precedence
		if !cliSetFlags["secure-key"] {
			if strings.TrimSpace(*secureKeyFlag) != "" {
				effectiveKey = strings.TrimSpace(*secureKeyFlag)
			} else {
				effectiveKey = resolveSecureKey("")
			}
		} else {
			effectiveKey = *secureKeyFlag
		}
		secOpts.Encrypted = *encryptedFlag
		secOpts.SecureKey = effectiveKey
		secOpts.VerifySignature = *verifySigFlag
		secOpts.PublicKeyPath = *pubKeyFlag
		secOpts.CertPath = *certFlag
		secOpts.CACertPath = *caCertFlag
		secOpts.KeyringPath = *keyringFlag
		secOpts.SignaturePath = *sigFileFlag
	}

	// 1. Optional XSD Validation Pass (runs xmllint if -xsd flag is provided)
	if *xsdPath != "" {
		if err := flowcore.ValidateXSD(*filePath, *xsdPath); err != nil {
			outputSystemError(err.Error())
			return 1
		}
	}

	// 2. Load and Parse XML File
	ctx := context.Background()
	fileBytes, verRes, err := LoadResourceVerified(ctx, *filePath, secOpts)
	if err != nil {
		outputSystemError(fmt.Sprintf("Error reading script file: %v", err))
		return 1
	}
	if verRes != nil && verRes.Valid && *debug {
		log.Printf("Digital signature verified successfully: %s via %s (signer: %s)", verRes.Format, verRes.Algorithm, verRes.SignerInfo)
	}

	if *xsltPath != "" {
		xsltBytes, err := os.ReadFile(*xsltPath)
		if err != nil {
			outputSystemError(fmt.Sprintf("Error reading XSLT file: %v", err))
			return 1
		}

		// Generate diagram prior to running XSLT transformation
		diagram, err := generateMermaid(fileBytes)
		if err != nil {
			outputSystemError(fmt.Sprintf("Mermaid generation error: %v", err))
			return 1
		}

		fileBytes, err = ProcessXSLT(fileBytes, xsltBytes, diagram, filePath)
		if err != nil {
			outputSystemError(fmt.Sprintf("XSLT processing error: %v", err))
			return 1
		}
		if *outFile != "" {
			_ = os.WriteFile(*outFile, fileBytes, 0600)
		}
		return 0
	}

	cfg, err := flowcore.ParseXMLConfig(fileBytes)
	if err != nil {
		outputSystemError(fmt.Sprintf("XML parsing error in script file: %v", err))
		return 1
	}

	varConfigs := cfg.Variables
	dbConfigs := cfg.Databases
	preflightNodes := cfg.PreflightNodes
	flowNodes := cfg.FlowNodes

	if *configPath != "" {
		cfgSecOpts := secOpts
		cfgSecOpts.SignaturePath = "" // Explicit -signature flag applies to pipeline file
		configBytes, cfgVerRes, err := LoadResourceVerified(ctx, *configPath, cfgSecOpts)
		if err != nil {
			outputSystemError(fmt.Sprintf("Error reading config override file: %v", err))
			return 1
		}
		if cfgVerRes != nil && cfgVerRes.Valid && *debug {
			log.Printf("Config digital signature verified: %s via %s (signer: %s)", cfgVerRes.Format, cfgVerRes.Algorithm, cfgVerRes.SignerInfo)
		}

		overrideCfg, err := flowcore.ParseXMLConfig(configBytes)
		if err != nil {
			outputSystemError(fmt.Sprintf("XML parsing error in config file: %v", err))
			return 1
		}

		varConfigs = append(varConfigs, overrideCfg.Variables...)
		dbConfigs = append(dbConfigs, overrideCfg.Databases...)
		preflightNodes = append(preflightNodes, overrideCfg.PreflightNodes...)
		flowNodes = append(flowNodes, overrideCfg.FlowNodes...)
	}

	// 3. Semantic AST Validation Pass
	if err := flowcore.ValidateAST(preflightNodes, flowNodes, dbConfigs); err != nil {
		outputSystemError(err.Error())
		return 1
	}

	if *validateOnly {
		outputJSON(&[]flowcore.ScriptResult{{
			ScriptID:      "system",
			ReturnCode:    0,
			ResultsString: "XML pipeline schema (XSD) and AST structure are valid.",
		}})
		return 0
	}

	// Select execution target node slice
	nodes := flowNodes
	if *preflight {
		nodes = preflightNodes
	}

	// 4. Initialize State and Execute Pipeline
	start := time.Now().UTC()
	fmt.Println("Pipeline Start Time:", start.Format("2006-01-02 15:04:05.000 UTC"))
	registry := flowcore.NewRegistry()

	if err := registry.InitVariables(varConfigs); err != nil {
		outputSystemError(err.Error())
		return 1
	}

	applyVariableOverrides(registry, *varOverrides)

	if err := registry.InitDatabases(dbConfigs); err != nil {
		outputSystemError(err.Error())
		return 1
	}
	defer registry.CloseDatabases()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 2)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	executor := flowcore.NewExecutor(registry)
	configureExecutorOptionsPath(executor, resourceSourceLabel(*optionsPath))
	executor.SetVerbose(*debug)
	executor.SetGoPath(*goPath)
	executor.SetInterpHook(func(opts *interp.Options) {
		opts.Unrestricted = false
	})

	// =========================================================================
	// DYNAMIC EVENT SINK ASSEMBLY & DATABASE CONNECTION
	// =========================================================================
	var sinks []flowcore.EventSink
	var logDB *sql.DB
	var driverType string
	var dbSink *DatabaseSink

	// Search dbConfigs in reverse order so -config database overrides take precedence
	var selectedLogDBCfg *flowcore.DatabaseConfig
	for i := len(dbConfigs) - 1; i >= 0; i-- {
		if dbConfigs[i].Name == "log_db" {
			selectedLogDBCfg = &dbConfigs[i]
			break
		}
	}

	if selectedLogDBCfg != nil {
		driverName := selectedLogDBCfg.Driver

		// Expand {{log_db_cs}} using merged variables from XML, -config, and -vars
		expandedDSN := resolveConnectionString(selectedLogDBCfg.ConnectionString, varConfigs, *varOverrides)

		if driverName == "" {
			driverName = detectDriverFromDSN(expandedDSN)
		}

		if *debug {
			log.Printf("Connecting to log_db with resolved DSN: %s", expandedDSN)
		}

		db, err := sql.Open(driverName, expandedDSN)
		if err != nil {
			log.Printf("Warning: failed to open log_db connection: %v", err)
		} else if err := db.PingContext(ctx); err != nil {
			log.Printf("Warning: failed to ping log_db: %v", err)
			_ = db.Close()
		} else {
			logDB = db
			driverType = detectDriverType(logDB)
			if driverType == "unknown" && driverName != "" {
				driverType = driverName
			}

			if *debug && logDB != nil {
				var currentDB string
				if err := logDB.QueryRowContext(ctx, "SELECT DB_NAME()").Scan(&currentDB); err == nil {
					log.Printf("Connected to 'log_db' [%s] with driver dialect: %s", currentDB, driverType)
				} else {
					log.Printf("Connected to 'log_db' with driver dialect: %s", driverType)
				}
			}

			dbSink = NewDatabaseSink(logDB, driverType)
			dbSink.debug = *debug
			dbSink.SetLogNodeOutput(*nodeOutputFlag)
			dbSink.SetRegistry(registry)
			dbSink.RegisterNodes(flowNodes)
			if len(preflightNodes) > 0 {
				dbSink.RegisterNodes(preflightNodes)
			}
			if *debug {
				spid, user, appName := dbSink.SessionIdentity()
				if spid != 0 || user != "" || appName != "" {
					log.Printf("Session identity for 'log_db': SPID=%d, db_user=%s, app_name=%s", spid, user, appName)
				}
			}
			sinks = append(sinks, dbSink)
			defer logDB.Close()
		}
	}

	// Attach console streaming sink if output format is stream
	if strings.ToLower(*format) == "stream" {
		fmt.Println("\n\nutc_runtime,run_id,execution_id,sequence,type,kind,id,status,user_name,hostname,options_path,error,row_counts_read,row_counts_written,row_counts_affected")
		sinks = append(sinks, &TextSink{Writer: os.Stdout})
	}

	// Register single or fan-out multi-sink
	if len(sinks) == 1 {
		executor.SetEventSink(sinks[0])
	} else if len(sinks) > 1 {
		executor.SetEventSink(&MultiSink{Sinks: sinks})
	}
	// =========================================================================

	var cancelOnce sync.Once
	var isCanceling atomic.Bool
	doneChan := make(chan struct{})
	defer close(doneChan)

	handleCancel := func() {
		cancelOnce.Do(func() {
			cancel()
			fmt.Fprintln(os.Stderr, "\n[Control-C] Pipeline execution canceled by user. Cleaning up...")

			// Make a quick attempt to log canceled into pipeline_run
			if logDB != nil {
				logCtx, logCancel := context.WithTimeout(context.Background(), 3*time.Second)
				err := recordRunSummaryToDB(logCtx, logDB, driverType, dbSink, runSummaryParams{
					FilePath:     *filePath,
					ConfigPath:   *configPath,
					OptionsPath:  *optionsPath,
					Status:       "canceled",
					StartedAt:    start,
					TaskCount:    len(nodes),
					ErrorClass:   "canceled",
					ErrorMessage: "Pipeline execution interrupted by user (Control-C)",
					Debug:        *debug,
				})
				if err != nil && *debug {
					log.Printf("Failed to log canceled run summary to database: %v", err)
				}
				logCancel()
			}

			// Cleanly close all database connections
			registry.CloseDatabases()
			if logDB != nil {
				_ = logDB.Close()
			}

			os.Exit(1)
		})
	}

	go func() {
		for {
			select {
			case <-sigChan:
				if isCanceling.Swap(true) {
					fmt.Fprintln(os.Stderr, "\n[Control-C] Forcing immediate exit...")
					os.Exit(1)
				}
				handleCancel()
			case <-doneChan:
				return
			}
		}
	}()

	if strings.ToLower(*format) == "stream" {
		var results flowcore.RunResult
		var execErr error
		if dbSink != nil && dbSink.LogNodeOutput() {
			scriptResults, err := executor.Execute(ctx, nodes)
			execErr = err
			if ctx.Err() != nil {
				handleCancel()
				return 1
			}
			if recErr := dbSink.RecordNodeOutputs(ctx, scriptResults); recErr != nil && *debug {
				log.Printf("Failed to record node outputs to database: %v", recErr)
			}
			runID, statusStr, errClassStr, errMsgStr := dbSink.RunDetails()
			if statusStr == "" {
				if execErr != nil {
					statusStr = string(flowcore.RunStatusFailed)
				} else {
					statusStr = string(flowcore.RunStatusSucceeded)
				}
			}
			userName, hostname := runtimeIdentity()
			results = flowcore.RunResult{
				RunID:        runID,
				Status:       flowcore.RunStatus(statusStr),
				StartedAt:    start,
				FinishedAt:   time.Now().UTC(),
				UserName:     userName,
				Hostname:     hostname,
				OptionsPath:  resourceSourceLabel(*optionsPath),
				ErrorClass:   flowcore.ErrorClass(errClassStr),
				ErrorMessage: errMsgStr,
				Nodes:        make([]flowcore.NodeResult, len(nodes)),
			}
		} else {
			results, execErr = executor.ExecuteRun(ctx, nodes)
			if ctx.Err() != nil {
				handleCancel()
				return 1
			}
		}

		if err := recordRunSummaryToDB(ctx, logDB, driverType, dbSink, runSummaryParams{
			RunID:        results.RunID,
			FilePath:     *filePath,
			ConfigPath:   *configPath,
			OptionsPath:  results.OptionsPath,
			Status:       string(results.Status),
			StartedAt:    results.StartedAt,
			FinishedAt:   results.FinishedAt,
			TaskCount:    len(results.Nodes),
			UserName:     results.UserName,
			Hostname:     results.Hostname,
			ErrorClass:   string(results.ErrorClass),
			ErrorMessage: results.ErrorMessage,
			Debug:        *debug,
		}); err != nil {
			log.Printf("Failed to log run summary to database: %v", err)
		}

		if execErr != nil {
			log.Printf("run %s finished with %s: %s", results.RunID, results.ErrorClass, results.ErrorMessage)
			return 1
		}

		outputStreamSummary(results, filePath, configPath)

	} else {
		results, execErr := executor.Execute(ctx, nodes)
		if ctx.Err() != nil {
			handleCancel()
			return 1
		}

		if dbSink != nil && dbSink.LogNodeOutput() {
			if err := dbSink.RecordNodeOutputs(ctx, results); err != nil && *debug {
				log.Printf("Failed to record node outputs to database: %v", err)
			}
		}

		// Record run summary if log_db connection exists
		if logDB != nil {
			runID, status, errClass, errMsg := "", "succeeded", "", ""
			if dbSink != nil {
				runID, status, errClass, errMsg = dbSink.RunDetails()
			}
			if execErr != nil {
				if status == "" || status == "succeeded" {
					status = "failed"
				}
				if errClass == "" {
					errClass = "ExecutionError"
				}
				if errMsg == "" {
					errMsg = execErr.Error()
				}
			}
			if status == "" {
				status = "succeeded"
			}
			if err := recordRunSummaryToDB(ctx, logDB, driverType, dbSink, runSummaryParams{
				RunID:        runID,
				FilePath:     *filePath,
				ConfigPath:   *configPath,
				OptionsPath:  *optionsPath,
				Status:       status,
				StartedAt:    start,
				TaskCount:    len(nodes),
				ErrorClass:   errClass,
				ErrorMessage: errMsg,
				Debug:        *debug,
			}); err != nil {
				log.Printf("Failed to log run summary to database: %v", err)
			}
		}

		if execErr != nil {
			return 1
		}

		switch strings.ToLower(*format) {
		case "markdown", "md", "table":
			outputMarkdownTable(&results)
		case "text":
			outputText(&results)
		case "json":
			outputRawJSON(&results)
		case "jsonpretty", "prettyjson":
			outputJSON(&results)
		case "csv":
			outputCSV(&results)
		default:
			outputText(&results)
		}
	}

	end := time.Now().UTC()
	duration := end.Sub(start)

	fmt.Println("Pipeline End Time:  ", end.Format("2006-01-02 15:04:05.000 UTC"))
	fmt.Println("Pipeline Duration:  ", duration)
	return 0
}

// resolveConnectionString expands {{variable_name}} templates using XML variables and CLI overrides
// resolveConnectionString expands {{variable_name}} templates using merged variables
func resolveConnectionString(dsn string, varConfigs []flowcore.VariableConfig, varOverrides string) string {
	// Build a map of variable key -> value with correct precedence:
	// 1. Base XML variables (scripts.xml)
	// 2. Override XML variables (-config)
	// 3. CLI variable overrides (-vars)
	varsMap := make(map[string]string)

	for _, v := range varConfigs {
		varsMap[v.Name] = v.Value
	}

	if strings.TrimSpace(varOverrides) != "" {
		pairs := strings.Split(varOverrides, ",")
		for _, pair := range pairs {
			parts := strings.SplitN(strings.TrimSpace(pair), "=", 2)
			if len(parts) == 2 {
				varsMap[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
			}
		}
	}

	resolved := dsn

	// Perform iterative replacement (handles nested variable references)
	for i := 0; i < 3; i++ {
		changed := false
		for k, v := range varsMap {
			placeholder := fmt.Sprintf("{{%s}}", k)
			if strings.Contains(resolved, placeholder) {
				resolved = strings.ReplaceAll(resolved, placeholder, v)
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	return resolved
}
