%global debug_package %{nil}
%define __strip /bin/true

Name:           flow-cli
Version:        %{_flow_version}
Release:        %{_flow_release}%{?dist}
Summary:        ETL Madness Flow CLI, crypto_tool, and db_importer
License:        MIT
URL:            https://github.com/etl-madness/flow-cli
Source0:        flow-cli-%{_flow_version}-staged.tar.gz

%description
ETL Madness Flow CLI is an XML-driven ETL and data workflow engine installed
under /opt/flow-cli so its utilities never conflict with existing system packages:
- /opt/flow-cli/bin/flow-cli: Core pipeline execution engine, validator,
  XSLT/Mermaid diagram generator, and repository manager.
- /opt/flow-cli/bin/crypto_tool: Standalone AES-256-GCM encryption/decryption,
  digital signing (OpenSSL, OpenPGP, PKCS#7/CMS), verification, and keygen tool.
- /opt/flow-cli/bin/db_importer: SQL Server XML importer and exporter.

%prep
%setup -q -c -n flow-cli-%{_flow_version}

%build
# Pre-compiled pure-Go static binaries and compressed docs are staged in Source0.

%install
rm -rf %{buildroot}
install -d -m 0755 %{buildroot}/opt/flow-cli/bin
install -m 0755 bin/flow-cli %{buildroot}/opt/flow-cli/bin/flow-cli
install -m 0755 bin/crypto_tool %{buildroot}/opt/flow-cli/bin/crypto_tool
install -m 0755 bin/db_importer %{buildroot}/opt/flow-cli/bin/db_importer

install -d -m 0755 %{buildroot}/opt/flow-cli/share/man/man1
install -m 0644 doc/man1/flow-cli.1.gz %{buildroot}/opt/flow-cli/share/man/man1/flow-cli.1.gz
install -m 0644 doc/man1/crypto_tool.1.gz %{buildroot}/opt/flow-cli/share/man/man1/crypto_tool.1.gz
install -m 0644 doc/man1/db_importer.1.gz %{buildroot}/opt/flow-cli/share/man/man1/db_importer.1.gz

install -d -m 0755 %{buildroot}/opt/flow-cli/share/man/man5
install -m 0644 doc/man5/flow-pipeline.5.gz %{buildroot}/opt/flow-cli/share/man/man5/flow-pipeline.5.gz

install -d -m 0755 %{buildroot}/opt/flow-cli/share/info
install -m 0644 doc/info/flow.info.gz %{buildroot}/opt/flow-cli/share/info/flow.info.gz
install -m 0644 doc/info/dir %{buildroot}/opt/flow-cli/share/info/dir

install -d -m 0755 %{buildroot}/opt/flow-cli/share/xsd
install -m 0644 xsd/pipeline.xsd %{buildroot}/opt/flow-cli/share/xsd/pipeline.xsd
install -m 0644 xsd/options.xsd %{buildroot}/opt/flow-cli/share/xsd/options.xsd

install -d -m 0755 %{buildroot}/opt/flow-cli/share/licenses
install -m 0644 LICENSE %{buildroot}/opt/flow-cli/share/licenses/LICENSE

install -d -m 0755 %{buildroot}/etc/profile.d
install -m 0644 profile.d/flow-cli.sh %{buildroot}/etc/profile.d/flow-cli.sh

%files
%license /opt/flow-cli/share/licenses/LICENSE
%dir /opt/flow-cli
%dir /opt/flow-cli/bin
/opt/flow-cli/bin/flow-cli
/opt/flow-cli/bin/crypto_tool
/opt/flow-cli/bin/db_importer
%dir /opt/flow-cli/share
%dir /opt/flow-cli/share/man
%dir /opt/flow-cli/share/man/man1
%dir /opt/flow-cli/share/man/man5
/opt/flow-cli/share/man/man1/flow-cli.1*
/opt/flow-cli/share/man/man1/crypto_tool.1*
/opt/flow-cli/share/man/man1/db_importer.1*
/opt/flow-cli/share/man/man5/flow-pipeline.5*
%dir /opt/flow-cli/share/info
/opt/flow-cli/share/info/flow.info*
/opt/flow-cli/share/info/dir
%dir /opt/flow-cli/share/xsd
/opt/flow-cli/share/xsd/pipeline.xsd
/opt/flow-cli/share/xsd/options.xsd
%dir /opt/flow-cli/share/licenses
%config(noreplace) /etc/profile.d/flow-cli.sh
