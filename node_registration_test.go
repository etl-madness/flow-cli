package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/etl-madness/flowcore"
)

func TestRegisterDatabaseNodeTargets(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sink := NewDatabaseSink(db, "sqlite")
	nodes := []flowcore.PipelineNode{
		{Kind: 		flowcore.NodeSQL, SQL: &flowcore.SQLElement{ID: "query", DBName: "source"}},
		{Kind: flowcore.NodeSQLBulk, SQLBulk: &flowcore.SQLBulkElement{ID: "bulk", DBName: "source"}},
		{Kind: flowcore.NodeKV, KV: &flowcore.KVElement{ID: "get", DBName: "cache"}},
		{Kind: flowcore.NodeKVBulk, KVBulk: &flowcore.KVBulkElement{ID: "copy", DBName: "cache"}},
		{Kind: flowcore.NodeKafka, Kafka: &flowcore.KafkaElement{ID: "consume", Operation: "read", DBName: "source", TargetTable: "events"}},
		{Kind: flowcore.NodeKafka, Kafka: &flowcore.KafkaElement{ID: "variable_write", Operation: "write"}},
		{Kind: flowcore.NodeKafka},
		{Kind: flowcore.NodeGroup, GroupID: "transaction", Transaction: true, DBName: "source", Children: []flowcore.PipelineNode{
			{Kind: flowcore.NodeSQL, SQL: &flowcore.SQLElement{ID: "nested", DBName: "source"}},
		}},
	}
	sink.RegisterNodes(nodes)
	for id, want := range map[string]NodeDBTarget{
		"query":       {NodeKind: "sql", DBName: "source"},
		"bulk":        {NodeKind: "sql_bulk", DBName: "source", TargetDB: "source"},
		"get":         {NodeKind: "kv", DBName: "cache"},
		"copy":        {NodeKind: "kv_bulk", DBName: "cache"},
		"consume":     {NodeKind: "kafka", DBName: "source"},
		"transaction": {NodeKind: "group", DBName: "source"},
		"nested":      {NodeKind: "sql", DBName: "source"},
	} {
		if got, ok := sink.nodeTargets[id]; !ok || got != want {
			t.Errorf("target %s = %+v (%t), want %+v", id, got, ok, want)
		}
	}
	for _, id := range []string{"variable_write"} {
		if _, ok := sink.nodeTargets[id]; ok {
			t.Errorf("Kafka node %q unexpectedly registered a database target", id)
		}
	}
	if got := sink.nodeTargets["group[7]/sql[0]"]; got.DBName != "source" {
		t.Fatalf("nested path target = %+v", got)
	}
}
