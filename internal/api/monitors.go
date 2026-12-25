package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// monitorSecrets monitör ayarlarında maskelenecek alanlar.
var monitorSecrets = map[string][]string{
	"http":                 {"basic_pass", "proxy_pass", "tls_key", "oauth_client_secret", "headers"},
	"mysql":                {"password"},
	"postgres":             {"password"},
	"pgbouncer":            {"password"},
	"pgpool":               {"password"},
	"mssql":                {"password"},
	"redis":                {"password"},
	"mongodb":              {"uri"},
	"mqtt":                 {"password"},
	"snmp":                 {"community", "auth_password", "priv_password"},
	"sftp":                 {"password", "private_key", "passphrase"},
	"ftp":                  {"password"},
	"imap":                 {"password"},
	"pop3":                 {"password"},
	"radius":               {"secret", "password"},
	"ldap":                 {"password"},
	"mailrt":               {"smtp_password", "imap_password"},
	"rabbitmq":             {"password"},
	"elasticsearch":        {"password", "api_key"},
	"haproxy":              {"password"},
	"patroni":              {"password"},
	"couchdb":              {"password"},
	"couchbase":            {"password"},
	"alertmanager":         {"password"},
	"solr":                 {"password"},
	"prom_targets":         {"password", "token"},
	"traefik":              {"password"},
	"powerdns":             {"api_key"},
	"proxmox":              {"token_secret"},
	"consul":               {"token"},
	"kong":                 {"token"},
	"kafka_connect":        {"password"},
	"jenkins":              {"token"},
	"logstash":             {"password"},
	"flink":                {"password"},
	"spark":                {"password"},
	"hdfs":                 {"password"},
	"yarn":                 {"password"},
	"storm":                {"password"},
	"tempo":                {"password"},
	"vmalert":              {"password"},
	"gatus":                {"password"},
	"arr":                  {"api_key"},
	"qdrant":               {"api_key"},
	"doris":                {"password"},
	"pinot":                {"password"},
	"weaviate":             {"api_key"},
	"dgraph":               {"token"},
	"centrifugo":           {"api_key"},
	"nifi":                 {"password", "token"},
	"fluentd":              {"password"},
	"trino":                {"password"},
	"scylla":               {"password"},
	"seaweedfs":            {"password"},
	"garage":               {"token"},
	"woodpecker":           {"token"},
	"teamcity":             {"token"},
	"redpanda":             {"password"},
	"portainer":            {"api_key"},
	"rundeck":              {"token"},
	"zeebe":                {"token", "password"},
	"maxscale":             {"password"},
	"arangodb":             {"password", "token"},
	"mattermost":           {"token"},
	"zammad":               {"token"},
	"ksqldb":               {"password"},
	"quickwit":             {"token"},
	"vespa":                {"token"},
	"dnsdist":              {"api_key"},
	"netbird":              {"token"},
	"homeassistant":        {"token"},
	"unraid":               {"api_key"},
	"openmediavault":       {"password"},
	"synology":             {"password"},
	"artifactory":          {"token"},
	"fortigate":            {"token"},
	"coder":                {"token"},
	"healthchecks":         {"api_key"},
	"argocd":               {"token"},
	"redash":               {"api_key"},
	"ollama":               {"token"},
	"vllm":                 {"token"},
	"triton":               {"token"},
	"tgi":                  {"token"},
	"openfga":              {"token"},
	"directus":             {"token"},
	"paperless":            {"token"},
	"supabase":             {"anon_key"},
	"listmonk":             {"token"},
	"mlflow":               {"password"},
	"openproject":          {"password"},
	"gotenberg":            {"password"},
	"routeros":             {"password"},
	"openwrt":              {"password"},
	"vcenter":              {"password"},
	"ovirt":                {"password"},
	"rancher":              {"token"},
	"truenas":              {"token"},
	"prtg":                 {"token"},
	"nagiosxi":             {"api_key"},
	"zabbix":               {"api_token"},
	"icinga2":              {"password"},
	"checkmk":              {"password"},
	"opnsense":             {"secret"},
	"unifi":                {"api_key"},
	"veeam":                {"password"},
	"awx":                  {"token", "password"},
	"graylog":              {"token", "password"},
	"netdata":              {"token"},
	"glances":              {"password"},
	"changedetection":      {"api_key"},
	"sabnzbd":              {"api_key"},
	"pbs":                  {"token_secret"},
	"beszel":               {"password"},
	"coolify":              {"token"},
	"headscale":            {"api_key"},
	"tailscale":            {"api_key"},
	"grafana":              {"token"},
	"loki":                 {"password"},
	"emqx":                 {"secret_key"},
	"technitium":           {"token"},
	"mailcow":              {"api_key"},
	"sentry":               {"token"},
	"xenorchestra":         {"token"},
	"influxdb":             {"token"},
	"kapacitor":            {"password"},
	"kopia":                {"password"},
	"duplicati":            {"password"},
	"speedtest":            {"token"},
	"traccar":              {"password", "token"},
	"qbittorrent":          {"password"},
	"transmission":         {"password"},
	"nzbget":               {"password"},
	"bazarr":               {"api_key"},
	"synapse":              {"admin_token"},
	"deluge":               {"password"},
	"wordpress":            {"password"},
	"cpanel":               {"token"},
	"plesk":                {"key"},
	"hestia":               {"secret_key"},
	"directadmin":          {"password"},
	"github_runners":       {"token"},
	"azure_agents":         {"token"},
	"azure_pipeline":       {"token"},
	"buildkite_agents":     {"token"},
	"buildkite_build":      {"token"},
	"bitrise_build":        {"token"},
	"codemagic_build":      {"token"},
	"bamboo_build":         {"token"},
	"buddy_pipeline":       {"token"},
	"aws_codepipeline":     {"secret_key", "session_token"},
	"aws_codebuild":        {"secret_key", "session_token"},
	"aws_codedeploy":       {"secret_key", "session_token"},
	"aws_beanstalk":        {"secret_key", "session_token"},
	"aws_cloudformation":   {"secret_key", "session_token"},
	"aws_ecs":              {"secret_key", "session_token"},
	"aws_lambda":           {"secret_key", "session_token"},
	"aws_cloudwatch":       {"secret_key", "session_token"},
	"aws_rds":              {"secret_key", "session_token"},
	"aws_rds_cluster":      {"secret_key", "session_token"},
	"aws_elasticache":      {"secret_key", "session_token"},
	"aws_ec2_status":       {"secret_key", "session_token"},
	"aws_sqs":              {"secret_key", "session_token"},
	"aws_backup":           {"secret_key", "session_token"},
	"aws_stepfunctions":    {"secret_key", "session_token"},
	"aws_glue":             {"secret_key", "session_token"},
	"aws_batch":            {"secret_key", "session_token"},
	"aws_elb_targets":      {"secret_key", "session_token"},
	"aws_route53_health":   {"secret_key", "session_token"},
	"aws_acm":              {"secret_key", "session_token"},
	"aws_ses":              {"secret_key", "session_token"},
	"aws_msk":              {"secret_key", "session_token"},
	"aws_mq":               {"secret_key", "session_token"},
	"aws_sagemaker":        {"secret_key", "session_token"},
	"aws_emr":              {"secret_key", "session_token"},
	"aws_fsx":              {"secret_key", "session_token"},
	"aws_efs":              {"secret_key", "session_token"},
	"aws_firehose":         {"secret_key", "session_token"},
	"aws_network_firewall": {"secret_key", "session_token"},
	"aws_config":           {"secret_key", "session_token"},
	"aws_secrets":          {"secret_key", "session_token"},
	"aws_kms":              {"secret_key", "session_token"},
	"aws_storage_gateway":  {"secret_key", "session_token"},
	"aws_vpn":              {"secret_key", "session_token"},
	"aws_tgw":              {"secret_key", "session_token"},
	"aws_mwaa":             {"secret_key", "session_token"},
	"aws_dms":              {"secret_key", "session_token"},
	"aws_transfer":         {"secret_key", "session_token"},
	"aws_workspaces":       {"secret_key", "session_token"},
	"aws_eks":              {"secret_key", "session_token"},
	"aws_dynamodb":         {"secret_key", "session_token"},
	"aws_apprunner":        {"secret_key", "session_token"},
	"aws_redshift":         {"secret_key", "session_token"},
	"aws_autoscaling":      {"secret_key", "session_token"},
	"aws_datasync":         {"secret_key", "session_token"},
	"gcp_cloudbuild":       {"credentials"},
	"gcp_cloudrun":         {"credentials"},
	"spinnaker_pipeline":   {"token"},
	"harness_pipeline":     {"token"},
	"vercel_deployment":    {"token"},
	"netlify_deploy":       {"token"},
	"render_deploy":        {"token"},
	"heroku_release":       {"token"},
	"railway_deploy":       {"token"},
	"koyeb_deploy":         {"token"},
	"dokploy_deploy":       {"token"},
	"scalingo_deploy":      {"token"},
	"upsun_activity":       {"token"},
	"coolify_deploy":       {"token"},
	"northflank_build":     {"token"},
	"amplify_job":          {"secret_key", "session_token"},
	"flyio_machines":       {"token"},
	"doapp_deploy":         {"token"},
	"cfpages_deploy":       {"token"},
	"github_workflow":      {"token"},
	"github_queue":         {"token"},
	"gitea_actions":        {"token"},
	"gitlab_runners":       {"token"},
	"gitlab_pipeline":      {"token"},
	"jenkins_job":          {"token"},
	"teamcity_build":       {"token"},
	"woodpecker_pipeline":  {"token"},
	"drone_build":          {"token"},
	"travis_build":         {"token"},
	"appveyor_build":       {"token"},
	"semaphore_pipeline":   {"token"},
	"bitbucket_pipeline":   {"token"},
	"concourse_job":        {"token"},
	"gocd_pipeline":        {"token"},
	"argo_workflows":       {"token"},
	"circleci_pipeline":    {"token"},
	"aria2":                {"secret"},
	"mosquitto":            {"password"},
	"watchtower":           {"token"},
	"urbackup":             {"password"},
	"omada":                {"client_secret"},
	"immich":               {"api_key"},
	"jellyfin":             {"api_key"},
	"emby":                 {"api_key"},
	"plex":                 {"token"},
	"authentik":            {"token"},
	"wazuh":                {"password"},
	"npm":                  {"password"},
	"librenms":             {"token"},
	"octopus":              {"token"},
	"litellm":              {"token"},
	"n8n":                  {"api_key"},
	"sonarqube":            {"passcode", "token"},
	"prefect":              {"api_key", "auth_string"},
	"jitsi":                {"password"},
	"pushgateway":          {"password"},
	"celery":               {"password"},
	"tomcat":               {"password"},
	"proxysql":             {"password"},
	"nexus":                {"password"},
	"rspamd":               {"password"},
	"openvpn":              {"password"},
	"nextcloud":            {"token"},
	"cockroach":            {"password"},
	"nomad":                {"token"},
	"syncthing":            {"api_key"},
	"dnsfilter":            {"password"},
	"clickhouse":           {"password"},
	"etcd":                 {"tls_key"},
	"s3":                   {"secret_key"},
	"kafka":                {"password"},
	"snds":                 {"key"},
	"grpc":                 {"metadata"}, // genelde yetkilendirme başlığı taşır
	"websocket":            {"headers"},  // genelde yetkilendirme başlığı taşır
}

func maskMonitorConfig(typ string, cfg json.RawMessage) json.RawMessage {
	if typ == typeHTTPSteps {
		return maskSteps(cfg)
	}
	keys := monitorSecrets[typ]
	if len(keys) == 0 {
		return cfg
	}
	var m map[string]any
	if json.Unmarshal(cfg, &m) != nil {
		return cfg
	}
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			m[k] = notify.Mask
		}
	}
	b, _ := json.Marshal(m)
	return b
}

// monitorSecretBound gizli alan maskeli (yani eski değeriyle) gönderildiğinde
// değişmemesi gereken alanlar. Hedef adres (host/port/url) zaten korunur; bu
// alanlar ise kayıtlı şifreyle başka bir sorgu çalıştırıp sonucunu okumayı,
// başka bir kullanıcı/veritabanı/anahtar/OID'e erişmeyi veya TLS'i kapatıp
// şifreyi açık ağda göndermeyi engeller. Değişiklik gerekiyorsa gizli alan
// yeniden girilmelidir.
var monitorSecretBound = map[string][]string{
	"http":                 {"basic_user", "proxy_user", "oauth_client_id", "oauth_scopes", "method", "body", "ignore_tls", "tls_ca", "max_redirects"},
	"postgres":             {"username", "database", "query", "expected", "sslmode"},
	"pgbouncer":            {"username", "sslmode"},
	"pgpool":               {"username", "sslmode", "database"},
	"mysql":                {"username", "database", "query", "expected", "tls"},
	"mssql":                {"username", "database", "query", "expected", "encrypt"},
	"redis":                {"username", "db", "tls", "key", "expected"},
	"mongodb":              {"database"},
	"mqtt":                 {"username", "topic", "ignore_tls", "keyword", "json_path", "json_op", "json_expected"},
	"snmp":                 {"version", "oid", "condition", "expected", "username", "auth_protocol", "priv_protocol"},
	"grpc":                 {"service", "tls", "ignore_tls"},
	"websocket":            {"send", "keyword", "ignore_tls"},
	"sftp":                 {"username", "host_key"},
	"ftp":                  {"username", "security", "ignore_tls"},
	"imap":                 {"username", "security", "ignore_tls"},
	"pop3":                 {"username", "security", "ignore_tls"},
	"radius":               {"username", "nas_identifier"},
	"ldap":                 {"bind_dn", "security", "ignore_tls"},
	"mailrt":               {"smtp_host", "smtp_port", "smtp_security", "smtp_user", "imap_host", "imap_port", "imap_security", "imap_user", "ignore_tls"},
	"rabbitmq":             {"username", "vhost", "queue", "ignore_tls"},
	"elasticsearch":        {"username", "ignore_tls"},
	"haproxy":              {"username", "ignore_tls"},
	"patroni":              {"username", "ignore_tls"},
	"couchdb":              {"username", "ignore_tls"},
	"couchbase":            {"username", "ignore_tls"},
	"alertmanager":         {"username", "ignore_tls"},
	"solr":                 {"username", "ignore_tls"},
	"prom_targets":         {"username", "ignore_tls"},
	"traefik":              {"username", "ignore_tls"},
	"powerdns":             {"server_id", "ignore_tls"},
	"proxmox":              {"token_id", "ignore_tls"},
	"consul":               {"ignore_tls"},
	"kong":                 {"ignore_tls"},
	"kafka_connect":        {"username", "ignore_tls"},
	"jenkins":              {"username", "ignore_tls"},
	"logstash":             {"username", "ignore_tls"},
	"flink":                {"username", "ignore_tls"},
	"spark":                {"username", "ignore_tls"},
	"hdfs":                 {"username", "ignore_tls"},
	"yarn":                 {"username", "ignore_tls"},
	"storm":                {"username", "ignore_tls"},
	"tempo":                {"username", "ignore_tls"},
	"vmalert":              {"username", "ignore_tls"},
	"gatus":                {"username", "ignore_tls"},
	"arr":                  {"app", "ignore_tls"},
	"qdrant":               {"ignore_tls"},
	"doris":                {"username", "check_frontends", "max_fe_down", "ignore_tls"},
	"pinot":                {"username", "ignore_tls"},
	"weaviate":             {"ignore_tls"},
	"dgraph":               {"zero_url", "ignore_tls"},
	"centrifugo":           {"ignore_tls"},
	"nifi":                 {"username", "ignore_tls"},
	"fluentd":              {"username", "ignore_tls"},
	"trino":                {"username", "ignore_tls"},
	"scylla":               {"username", "ignore_tls"},
	"seaweedfs":            {"username", "ignore_tls"},
	"garage":               {"ignore_tls"},
	"woodpecker":           {"ignore_tls"},
	"teamcity":             {"ignore_tls"},
	"redpanda":             {"username", "ignore_tls"},
	"portainer":            {"ignore_tls"},
	"rundeck":              {"ignore_tls"},
	"zeebe":                {"username", "ignore_tls"},
	"maxscale":             {"username", "ignore_tls"},
	"arangodb":             {"username", "ignore_tls"},
	"mattermost":           {"ignore_tls"},
	"zammad":               {"ignore_issues", "ignore_tls"},
	"ksqldb":               {"username", "ignore_tls"},
	"quickwit":             {"ignore_tls"},
	"vespa":                {"config_url", "ignore_tls"},
	"dnsdist":              {"ignore_tls"},
	"netbird":              {"ignore_tls"},
	"homeassistant":        {"ignore_tls"},
	"unraid":               {"ignore_tls"},
	"openmediavault":       {"ignore_tls", "username"},
	"synology":             {"ignore_tls", "username"},
	"artifactory":          {"ignore_tls"},
	"fortigate":            {"ignore_tls"},
	"coder":                {"ignore_tls"},
	"healthchecks":         {"ignore_tls"},
	"argocd":               {"ignore_tls"},
	"redash":               {"ignore_tls"},
	"ollama":               {"ignore_tls"},
	"vllm":                 {"ignore_tls"},
	"triton":               {"ignore_tls"},
	"litellm":              {"ignore_tls"},
	"tyk":                  {"ignore_tls"},
	"tgi":                  {"ignore_tls"},
	"langfuse":             {"ignore_tls"},
	"unleash":              {"ignore_tls"},
	"openfga":              {"ignore_tls", "store_id"},
	"mlflow":               {"ignore_tls", "username"},
	"hasura":               {"ignore_tls"},
	"pocketbase":           {"ignore_tls"},
	"directus":             {"ignore_tls"},
	"paperless":            {"ignore_tls"},
	"kratos":               {"ignore_tls"},
	"bookstack":            {"ignore_tls"},
	"plausible":            {"ignore_tls"},
	"gotify":               {"ignore_tls"},
	"gotenberg":            {"ignore_tls", "username"},
	"routeros":             {"ignore_tls", "username"},
	"openwrt":              {"ignore_tls", "username"},
	"vcenter":              {"ignore_tls", "username"},
	"ovirt":                {"ignore_tls", "username"},
	"rancher":              {"ignore_tls"},
	"truenas":              {"ignore_tls"},
	"prtg":                 {"ignore_tls"},
	"nagiosxi":             {"ignore_tls"},
	"zabbix":               {"ignore_tls"},
	"icinga2":              {"ignore_tls", "username"},
	"checkmk":              {"ignore_tls", "username"},
	"opnsense":             {"ignore_tls", "key"},
	"unifi":                {"ignore_tls"},
	"veeam":                {"ignore_tls", "username"},
	"awx":                  {"ignore_tls", "username"},
	"gitea":                {"ignore_tls"},
	"graylog":              {"ignore_tls", "username"},
	"netdata":              {"ignore_tls"},
	"glances":              {"ignore_tls", "username"},
	"scrutiny":             {"ignore_tls"},
	"changedetection":      {"ignore_tls", "tag"},
	"sabnzbd":              {"ignore_tls"},
	"pbs":                  {"token_id", "ignore_tls"},
	"beszel":               {"username", "ignore_tls"},
	"coolify":              {"ignore_tls"},
	"headscale":            {"ignore_tls"},
	"tailscale":            {"ignore_tls", "tailnet"},
	"grafana":              {"ignore_tls"},
	"loki":                 {"ignore_tls", "username", "tenant"},
	"emqx":                 {"ignore_tls", "api_key"},
	"technitium":           {"ignore_tls"},
	"mailcow":              {"ignore_tls"},
	"sentry":               {"ignore_tls"},
	"xenorchestra":         {"ignore_tls"},
	"influxdb":             {"ignore_tls"},
	"kapacitor":            {"ignore_tls", "username"},
	"kopia":                {"ignore_tls", "username"},
	"duplicati":            {"ignore_tls"},
	"speedtest":            {"ignore_tls"},
	"traccar":              {"ignore_tls", "user"},
	"qbittorrent":          {"ignore_tls", "username"},
	"transmission":         {"ignore_tls", "username"},
	"nzbget":               {"ignore_tls", "username"},
	"bazarr":               {"ignore_tls", "ignore"},
	"synapse":              {"ignore_tls"},
	"deluge":               {"ignore_tls"},
	"wordpress":            {"user", "ignore_tls"},
	"cpanel":               {"user", "ignore_tls"},
	"plesk":                {"ignore_tls"},
	"hestia":               {"access_key", "ignore_tls"},
	"directadmin":          {"username", "ignore_tls"},
	"github_runners":       {"api_url", "ignore_tls", "owner"},
	"azure_agents":         {"url", "ignore_tls"},
	"azure_pipeline":       {"url", "ignore_tls"},
	"buildkite_agents":     {"api_url", "ignore_tls"},
	"buildkite_build":      {"api_url", "ignore_tls"},
	"bitrise_build":        {"api_url", "ignore_tls"},
	"codemagic_build":      {"api_url", "ignore_tls"},
	"bamboo_build":         {"url", "username", "ignore_tls"},
	"buddy_pipeline":       {"api_url", "ignore_tls"},
	"aws_codepipeline":     {"api_url", "region", "access_key", "ignore_tls"},
	"aws_codebuild":        {"api_url", "region", "access_key", "ignore_tls"},
	"aws_codedeploy":       {"api_url", "region", "application", "group", "access_key", "ignore_tls"},
	"aws_beanstalk":        {"api_url", "region", "access_key", "ignore_tls"},
	"aws_cloudformation":   {"api_url", "region", "access_key", "ignore_tls"},
	"aws_ecs":              {"api_url", "region", "access_key", "ignore_tls"},
	"aws_lambda":           {"api_url", "region", "access_key", "ignore_tls"},
	"aws_cloudwatch":       {"api_url", "region", "access_key", "ignore_tls"},
	"aws_rds":              {"api_url", "region", "access_key", "ignore_tls"},
	"aws_rds_cluster":      {"api_url", "region", "access_key", "ignore_tls"},
	"aws_elasticache":      {"api_url", "region", "access_key", "ignore_tls"},
	"aws_ec2_status":       {"api_url", "region", "access_key", "ignore_tls"},
	"aws_sqs":              {"api_url", "queue", "region", "access_key", "ignore_tls"},
	"aws_backup":           {"api_url", "region", "access_key", "ignore_tls"},
	"aws_stepfunctions":    {"api_url", "region", "access_key", "ignore_tls"},
	"aws_glue":             {"api_url", "region", "access_key", "ignore_tls"},
	"aws_batch":            {"api_url", "job_queue", "region", "access_key", "ignore_tls"},
	"aws_elb_targets":      {"api_url", "target_group", "region", "access_key", "ignore_tls"},
	"aws_route53_health":   {"api_url", "health_check", "access_key", "ignore_tls"},
	"aws_acm":              {"api_url", "certificate", "access_key", "ignore_tls"},
	"aws_ses":              {"api_url", "region", "access_key", "ignore_tls"},
	"aws_msk":              {"api_url", "cluster", "access_key", "ignore_tls"},
	"aws_mq":               {"api_url", "broker", "region", "access_key", "ignore_tls"},
	"aws_sagemaker":        {"api_url", "endpoint", "region", "access_key", "ignore_tls"},
	"aws_emr":              {"api_url", "cluster", "region", "access_key", "ignore_tls"},
	"aws_fsx":              {"api_url", "file_system", "region", "access_key", "ignore_tls"},
	"aws_efs":              {"api_url", "file_system", "region", "access_key", "ignore_tls"},
	"aws_firehose":         {"api_url", "stream", "region", "access_key", "ignore_tls"},
	"aws_network_firewall": {"api_url", "firewall", "region", "access_key", "ignore_tls"},
	"aws_config":           {"api_url", "region", "access_key", "ignore_tls"},
	"aws_secrets":          {"api_url", "region", "access_key", "ignore_tls"},
	"aws_kms":              {"api_url", "region", "access_key", "ignore_tls"},
	"aws_storage_gateway":  {"api_url", "region", "access_key", "ignore_tls"},
	"aws_vpn":              {"api_url", "region", "access_key", "ignore_tls"},
	"aws_tgw":              {"api_url", "region", "access_key", "ignore_tls"},
	"aws_mwaa":             {"api_url", "environment", "region", "access_key", "ignore_tls"},
	"aws_dms":              {"api_url", "task", "region", "access_key", "ignore_tls"},
	"aws_transfer":         {"api_url", "server", "region", "access_key", "ignore_tls"},
	"aws_workspaces":       {"api_url", "workspace", "region", "access_key", "ignore_tls"},
	"aws_eks":              {"api_url", "region", "cluster", "access_key", "ignore_tls"},
	"aws_dynamodb":         {"api_url", "region", "table", "access_key", "ignore_tls"},
	"aws_apprunner":        {"api_url", "region", "service", "access_key", "ignore_tls"},
	"aws_redshift":         {"api_url", "region", "cluster", "access_key", "ignore_tls"},
	"aws_autoscaling":      {"api_url", "region", "group", "access_key", "ignore_tls"},
	"aws_datasync":         {"api_url", "task", "account", "region", "access_key", "ignore_tls"},
	"gcp_cloudbuild":       {"api_url", "ignore_tls"},
	"gcp_cloudrun":         {"api_url", "ignore_tls"},
	"spinnaker_pipeline":   {"url", "username", "ignore_tls"},
	"harness_pipeline":     {"url", "account", "ignore_tls"},
	"vercel_deployment":    {"project", "team"},
	"netlify_deploy":       {"site"},
	"render_deploy":        {"service"},
	"heroku_release":       {"app"},
	"railway_deploy":       {"service"},
	"koyeb_deploy":         {"service"},
	"dokploy_deploy":       {"service", "kind"},
	"scalingo_deploy":      {"app", "region"},
	"upsun_activity":       {"project", "environment", "vendor"},
	"coolify_deploy":       {"app", "ignore_tls"},
	"northflank_build":     {"project", "service"},
	"amplify_job":          {"api_url", "region", "access_key", "ignore_tls"},
	"flyio_machines":       {"app"},
	"doapp_deploy":         {"app"},
	"cfpages_deploy":       {"account", "project"},
	"github_workflow":      {"api_url", "ignore_tls", "owner"},
	"github_queue":         {"api_url", "ignore_tls", "owner"},
	"gitea_actions":        {"url", "ignore_tls", "owner"},
	"gitlab_runners":       {"url", "ignore_tls"},
	"gitlab_pipeline":      {"url", "ignore_tls"},
	"jenkins_job":          {"url", "username", "ignore_tls"},
	"teamcity_build":       {"url", "ignore_tls"},
	"woodpecker_pipeline":  {"url", "ignore_tls"},
	"drone_build":          {"url", "ignore_tls"},
	"travis_build":         {"url", "ignore_tls"},
	"appveyor_build":       {"url", "ignore_tls"},
	"semaphore_pipeline":   {"url", "ignore_tls"},
	"bitbucket_pipeline":   {"api_url", "username"},
	"concourse_job":        {"url", "username", "ignore_tls"},
	"gocd_pipeline":        {"url", "username", "ignore_tls"},
	"argo_workflows":       {"url", "ignore_tls"},
	"circleci_pipeline":    {"url", "ignore_tls"},
	"aria2":                {"ignore_tls"},
	"mosquitto":            {"username", "ignore_tls"},
	"watchtower":           {"ignore_tls"},
	"urbackup":             {"ignore_tls", "username"},
	"omada":                {"ignore_tls", "client_id", "omadac_id"},
	"immich":               {"ignore_tls"},
	"jellyfin":             {"ignore_tls"},
	"emby":                 {"ignore_tls"},
	"plex":                 {"ignore_tls"},
	"authentik":            {"ignore_tls"},
	"wazuh":                {"username", "ignore_tls"},
	"npm":                  {"email", "ignore_tls"},
	"librenms":             {"ignore_tls"},
	"octopus":              {"ignore_tls"},
	"cloudflared":          {"ignore_tls"},
	"kuma_status":          {"ignore_tls"},
	"openproject":          {"ignore_tls", "username"},
	"chatwoot":             {"ignore_tls"},
	"frigate":              {"ignore_tls"},
	"supabase":             {"ignore_tls"},
	"listmonk":             {"ignore_tls", "api_user"},
	"n8n":                  {"ignore_tls"},
	"sonarqube":            {"ignore_tls"},
	"prefect":              {"ignore_tls"},
	"jitsi":                {"username", "ignore_tls"},
	"pushgateway":          {"username", "ignore_tls"},
	"celery":               {"username", "ignore_tls"},
	"tomcat":               {"username", "ignore_tls"},
	"proxysql":             {"username"},
	"nexus":                {"username", "ignore_tls"},
	"rspamd":               {"ignore_tls"},
	"nextcloud":            {"ignore_tls"},
	"cockroach":            {"username", "ignore_tls"},
	"nomad":                {"ignore_tls"},
	"syncthing":            {"ignore_tls"},
	"dnsfilter":            {"product", "username", "ignore_tls"},
	"clickhouse":           {"username", "ignore_tls"},
	"etcd":                 {"tls_ca", "tls_cert", "ignore_tls"},
	"s3":                   {"endpoint", "region", "bucket", "access_key", "path_style", "ignore_tls"},
	"kafka":                {"brokers", "username", "sasl", "tls", "ignore_tls"},
}

func mergeMonitorSecrets(typ string, newCfg, oldCfg json.RawMessage) (json.RawMessage, error) {
	if typ == typeHTTPSteps {
		return restoreSteps(newCfg, oldCfg)
	}
	keys := monitorSecrets[typ]
	if len(keys) == 0 {
		return newCfg, nil
	}
	var normalize func(json.RawMessage) (json.RawMessage, error)
	if c, ok := check.Get(typ); ok {
		normalize = c.Normalize
	}
	return notify.MergeSecretsBound(keys, monitorSecretBound[typ], normalize, newCfg, oldCfg)
}

type monitorView struct {
	store.Monitor
	Target          string  `json:"target"`
	NotificationIDs []int64 `json:"notification_ids"`
	// TagNotificationIDs etiket kuralıyla bağlanan kanallar (açık bağlantılara
	// ek; yalnızca gösterim, kaydetmede gönderilmez).
	TagNotificationIDs []int64            `json:"tag_notification_ids"`
	Tags               []store.MonitorTag `json:"tags"`
	Uptime24h          *float64           `json:"uptime_24h"`
	Bars               []store.Bucket     `json:"bars"`
	InMaintenance      bool               `json:"in_maintenance"` // şu an etkin bir bakım penceresinde (durdurulmuşsa false)
	// Locations kontrol konumları (probes.go); varsayılan: yalnızca ana sunucu.
	Locations store.LocationSetup `json:"locations"`
	// OpenIncidentID süren olayın kimliği (listede "Olayı gör"); yoksa null.
	OpenIncidentID *int64 `json:"open_incident_id"`
	// OpenPartialIncidentID süren konum kesintisinin (bir konum çalışmıyor,
	// monitörün genel durumu çalışıyor) kimliği; yoksa null.
	OpenPartialIncidentID *int64 `json:"open_partial_incident_id"`
	// OpenDegradedIncidentID süren yavaş yanıt olayının kimliği; yoksa null.
	OpenDegradedIncidentID *int64 `json:"open_degraded_incident_id"`
	// Geniş ekran listesi için: son kontrollerin yanıt süreleri (eskiden yeniye;
	// store.PingDown başarısız, store.PingNone ölçümsüz), 7/30 günlük çalışma
	// oranı ve çok konumlu monitörde konumların canlı durumu.
	Pings     []int64       `json:"pings"`
	Uptime7d  *float64      `json:"uptime_7d"`
	Uptime30d *float64      `json:"uptime_30d"`
	LocStates []locationDot `json:"loc_states,omitempty"`
}

// recentPings listede küçük yanıt süresi grafiği için tutulan son kontrol sayısı.
const recentPings = 30

// locationDot listedeki konum noktası (ayrıntı ve mesaj detay sayfasında).
type locationDot struct {
	ProbeID int64  `json:"probe_id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	PingMs  int64  `json:"ping_ms"`
}

// hourlyBars son 24 saatin saatlik kovalarını, boş saatleri de doldurarak döner.
func hourlyBars(now time.Time, buckets []store.Bucket) ([]store.Bucket, *float64) {
	start := now.Unix() - now.Unix()%3600 - 23*3600
	byTime := make(map[int64]store.Bucket, len(buckets))
	for _, b := range buckets {
		byTime[b.Time] = b
	}
	bars := make([]store.Bucket, 24)
	var up, down int64
	for i := range bars {
		t := start + int64(i)*3600
		b, ok := byTime[t]
		if !ok {
			b = store.Bucket{Time: t, PingAvg: -1, PingMin: -1, PingMax: -1}
		}
		bars[i] = b
		up += b.Up
		down += b.Down
	}
	if up+down == 0 {
		return bars, nil
	}
	pct := 100 * float64(up) / float64(up+down)
	return bars, &pct
}

func (s *Server) buildViews(r *http.Request, monitors []store.Monitor) ([]monitorView, error) {
	now := s.now()
	hourly, err := s.store.HourlyAll(r.Context(), now.Unix()-now.Unix()%3600-23*3600)
	if err != nil {
		return nil, err
	}
	links, err := s.store.MonitorNotificationIDs(r.Context())
	if err != nil {
		return nil, err
	}
	tagLinks, err := s.store.TagNotificationIDs(r.Context())
	if err != nil {
		return nil, err
	}
	locs, err := s.store.AllMonitorLocations(r.Context())
	if err != nil {
		return nil, err
	}
	tags, err := s.store.MonitorTags(r.Context())
	if err != nil {
		return nil, err
	}
	// Az sayıda monitörde (detay, kaydetme, mobil sorun kartları) yalnızca onlar
	// sorgulanır; listede tüm monitörler tek sorguyla (monitör başına sorgu yok).
	var only []int64
	if len(monitors) <= 50 {
		for _, m := range monitors {
			only = append(only, m.ID)
		}
	}
	pings, err := s.store.RecentPings(r.Context(), only, recentPings)
	if err != nil {
		return nil, err
	}
	windows, err := s.store.UptimeWindows(r.Context(), only, now.Unix()-7*86400, now.Unix()-30*86400)
	if err != nil {
		return nil, err
	}
	u := userFrom(r)
	vis, full := visibleTo(u), canSeeConfig(u)
	lang := userLang(r) // son mesaj Türkçe saklanır; yanıt diline çevrilir
	// Açık olay yalnızca çalışmayan (veya tekrar denenen) monitörlerde aranır;
	// sorgu monitör dizinini kullanır, olay tablosu taranmaz.
	var troubled []int64
	for _, m := range monitors {
		if vis.can(m.ID) && (m.Status == store.StatusDown || m.Status == store.StatusPending) {
			troubled = append(troubled, m.ID)
		}
	}
	openIncidents, err := s.store.OpenIncidentIDs(r.Context(), troubled)
	if err != nil {
		return nil, err
	}
	openPartials, err := s.store.OpenPartialIncidentIDs(r.Context())
	if err != nil {
		return nil, err
	}
	openDegraded, err := s.store.OpenDegradedIncidentIDs(r.Context())
	if err != nil {
		return nil, err
	}
	out := make([]monitorView, 0, len(monitors))
	for _, m := range monitors {
		if !vis.can(m.ID) {
			continue
		}
		bars, up := hourlyBars(now, hourly[m.ID])
		// Hedef, gizli alanlar maskelenmeden önce hesaplanır (ör. MongoDB URI'sinden
		// kimlik bilgisi atılmış sunucu adresi); Target zaten şifre içermez.
		target := engine.Target(m)
		m.Config = maskMonitorConfig(m.Type, m.Config)
		ids := links[m.ID]
		if ids == nil {
			ids = []int64{}
		}
		tagIDs := tagLinks[m.ID]
		if tagIDs == nil {
			tagIDs = []int64{}
		}
		if !full {
			// İzleyici: adrese gömülü kullanıcı adı/şifre ve sorgu (token olabilir),
			// ayarlar, push token'ı ve bildirim bağlantıları gizli.
			target = publicTarget(target)
			m.LastMessage = viewerMessage(u, m.Type, m.Status, m.LastMessage)
			m.Config, m.PushToken, ids, tagIDs = json.RawMessage("{}"), "", []int64{}, []int64{}
			m.ServerID = 0
		}
		m.LastMessage = i18n.Message(lang, m.LastMessage)
		if m.Type == check.TypeGroup {
			target = i18n.Message(lang, target) // "3 monitör"
		}
		loc, ok := locs[m.ID]
		if !ok {
			loc = store.DefaultLocations()
		}
		mt := tags[m.ID]
		if mt == nil {
			mt = []store.MonitorTag{}
		}
		var incident *int64
		if iid, ok := openIncidents[m.ID]; ok {
			incident = &iid
		}
		var partial, degraded *int64
		if iid, ok := openPartials[m.ID]; ok {
			partial = &iid
		}
		if iid, ok := openDegraded[m.ID]; ok {
			degraded = &iid
		}
		p := pings[m.ID]
		if p == nil {
			p = []int64{}
		}
		v := monitorView{Monitor: m, Target: target, NotificationIDs: ids, TagNotificationIDs: tagIDs, Tags: mt, Uptime24h: up, Bars: bars,
			InMaintenance: m.Active && s.engine.InMaintenance(m.ID, now), Locations: loc, OpenIncidentID: incident,
			OpenPartialIncidentID: partial, OpenDegradedIncidentID: degraded, Pings: p}
		if w := windows[m.ID]; w != nil {
			v.Uptime7d, v.Uptime30d = w[0], w[1]
		}
		if st, ok := s.engine.LocationStatuses(m.ID); ok {
			v.LocStates = make([]locationDot, len(st))
			for i, l := range st {
				v.LocStates[i] = locationDot{ProbeID: l.ProbeID, Name: locationName(lang, l.Name), Status: l.Status, PingMs: l.PingMs}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Server) listMonitors(w http.ResponseWriter, r *http.Request) {
	monitors, err := s.store.ListMonitors(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	if tag := r.URL.Query().Get("tag"); tag != "" {
		var ok bool
		if monitors, ok = s.filterByTag(w, r, monitors, tag); !ok {
			return
		}
	}
	views, err := s.buildViews(r, monitors)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) getMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err == nil && !visibleTo(userFrom(r)).can(id) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	views, err := s.buildViews(r, []store.Monitor{m})
	if err != nil {
		s.dbError(w, err)
		return
	}
	now := s.now().Unix()
	uptime := map[string]*float64{}
	for key, days := range map[string]int64{"24h": 1, "7d": 7, "30d": 30, "90d": 90} {
		pct, ok, err := s.store.Uptime(r.Context(), id, now-days*86400)
		if err != nil {
			s.dbError(w, err)
			return
		}
		if ok {
			uptime[key] = &pct
		} else {
			uptime[key] = nil
		}
	}
	avg, err := s.store.AvgPing(r.Context(), id, now-86400)
	if err != nil {
		s.dbError(w, err)
		return
	}
	incidentStart, _ := s.store.OpenIncidentStart(r.Context(), id)
	incidentID, _ := s.store.OpenIncidentID(r.Context(), id)
	out := map[string]any{
		"monitor": views[0], "uptime": uptime, "avg_ping_24h": avg, "open_incident_since": incidentStart,
		"open_incident_id": incidentID,
	}
	// ÜRÜN-48: SLA hedefi varsa hata bütçesi.
	if v, err := s.monitorSLA(r, id); err != nil {
		s.dbError(w, err)
		return
	} else if v != nil {
		out["sla"] = v
	}
	// ÜRÜN-57: push izleyicide son gövdeli sinyalin çıktısı.
	if m.Type == check.TypePush {
		if o, err := s.store.GetPushOutput(r.Context(), id); err == nil && o != nil {
			out["push_output"] = o
		}
	}
	// ÜRÜN-26b: içerik izleme açıksa son özet ve son değişiklik.
	if contentChangeOn(m.Type, m.Config) {
		if c, err := s.store.MonitorContent(r.Context(), id); err == nil && c != nil {
			out["content"] = map[string]any{
				"mode": c.Mode, "excerpt": c.Excerpt, "prev_excerpt": c.PrevExcerpt,
				"changed_at": c.ChangedAt, "baseline_at": c.UpdatedAt,
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// closeMonitorIncidents monitörün açık olaylarını (normal ve kısmi kesinti)
// kapatır: durdurma ve hedef değişikliği. İşlem geçmişi kaydını incidentNote yazar.
func (s *Server) closeMonitorIncidents(r *http.Request, id int64) error {
	now := s.now().Unix()
	if _, err := s.store.ResolveIncident(r.Context(), id, now); err != nil {
		return err
	}
	_, _, err := s.store.ResolvePartialIncident(r.Context(), id, now)
	return err
}

// incidentNote monitörün açık olayı varsa işlem geçmişine kullanıcı işlemini
// yazar (düzenleme, durdurma). closed: bu işlem olayı kapatıyor.
func (s *Server) incidentNote(r *http.Request, monitorID int64, kind string, closed bool) {
	msg := "Monitör ayarları değiştirildi"
	switch {
	case kind == store.EventPaused:
		msg = "Monitör durduruldu; olay kapatıldı"
	case closed:
		msg = "Monitörün hedefi değiştirildi; olay kapatıldı"
	}
	u := userFrom(r)
	name := u.DisplayName
	if name == "" {
		name = u.Username
	}
	ev := store.IncidentEvent{Time: s.now().Unix(), Kind: kind, Message: msg,
		Data: store.EventData(map[string]any{"user": name, "closed": closed})}
	if err := s.store.AddOpenIncidentEvent(r.Context(), monitorID, ev); err != nil {
		s.log.Error("olay kaydı yazılamadı", "monitor", monitorID, "hata", err)
	}
}

// monitorInput monitör ekleme/düzenleme gövdesi.
type monitorInput struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Description   string `json:"description"`
	Interval      int    `json:"interval"`
	RetryInterval int    `json:"retry_interval"`
	MaxRetries    int    `json:"max_retries"`
	// RecoveryRetries düzelme onayı (ÜRÜN-113, 0-10); alan yoksa güncellemede değişmez.
	RecoveryRetries *int `json:"recovery_retries"`
	// FlapChanges / FlapWindowMin kararsızlık algılama (ÜRÜN-114; 0 = kapalı,
	// 3-20 değişim, 5-1440 dk); alan yoksa güncellemede değişmez.
	FlapChanges     *int            `json:"flap_changes"`
	FlapWindowMin   *int            `json:"flap_window_min"`
	Timeout         int             `json:"timeout"`
	ResendEvery     int             `json:"resend_every"`
	UpsideDown      bool            `json:"upside_down"`
	Config          json.RawMessage `json:"config"`
	NotificationIDs *[]int64        `json:"notification_ids"` // null: varsayılan kanallar
	// Yavaş yanıt eşiği (ms; 0 = kapalı) ve ortalama penceresi (kontrol sayısı;
	// 0 = varsayılan 3). Eski arayüz göndermezse kapalı kalır / varsayılan.
	SlowMs     int `json:"slow_ms"`
	SlowChecks int `json:"slow_checks"`
	// Sapma eşiği (ÜRÜN-23): taban p95 x SlowFactor (0 = kapalı, 1.2-20),
	// en az SlowMinMs (0-600000).
	SlowFactor float64 `json:"slow_factor"`
	SlowMinMs  int     `json:"slow_min_ms"`
	// DomainExpiry alan adı bitiş uyarısı (RDAP); gönderilmezse açık.
	DomainExpiry *bool `json:"domain_expiry"`
	// ServerID çalıştığı sunucu; 0 bağı kaldırır, alan yoksa değişmez.
	ServerID *int64 `json:"server_id"`
	// DependsOn üst monitör; 0 bağı kaldırır, alan yoksa değişmez.
	DependsOn *int64 `json:"depends_on"`
	// RunbookURL çözüm adımlarının adresi (ÜRÜN-58; http/https, en çok 500);
	// "" kaldırır, alan yoksa değişmez.
	RunbookURL *string `json:"runbook_url"`
}

// validRunbookURL boş ya da http/https mutlak adres.
func validRunbookURL(v string) bool {
	if v == "" {
		return true
	}
	if len(v) > 500 || strings.ContainsAny(v, " \t\r\n") {
		return false
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func between(v, lo, hi int) bool { return v >= lo && v <= hi }

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// toMonitor girdiyi doğrular; hata mesajı kullanıcıya gösterilir. strict:
// zaman aşımı kontrol (ve tekrar deneme) aralığından kısa olmalı — kontrol
// bir sonrakine kadar bitsin. İçe aktarmada kapalıdır (eski kayıtlar
// düşürülerek alınır; bkz. backup.go) ve testlerde kapatılır (aralıklar
// milisaniye biriminde; bkz. Server.relaxTimeoutRule).
func (in *monitorInput) toMonitor(strict bool) (store.Monitor, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		return store.Monitor{}, errors.New("Ad 1-100 karakter olmalı")
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		return store.Monitor{}, errors.New("Açıklama en fazla 500 karakter olabilir")
	}
	var recovery int
	if in.RecoveryRetries != nil && in.Type != check.TypeManual {
		recovery = *in.RecoveryRetries
	}
	var runbook string
	if in.RunbookURL != nil {
		runbook = strings.TrimSpace(*in.RunbookURL)
		*in.RunbookURL = runbook
		if !validRunbookURL(runbook) {
			return store.Monitor{}, errors.New("Runbook adresi http:// ya da https:// ile başlayan geçerli bir adres olmalı (en çok 500 karakter)")
		}
	}
	checker, ok := check.Get(in.Type)
	if !ok {
		return store.Monitor{}, errors.New("Geçersiz monitör tipi")
	}
	if in.Interval == 0 {
		in.Interval = 60
		if in.Type == "rbl" {
			in.Interval = check.RBLMinInterval
		}
		if in.Type == "snds" {
			in.Interval = check.SNDSMinInterval
		}
		if in.Type == "mailauth" {
			in.Interval = check.MailAuthMinInterval
		}
		if in.Type == "ct" {
			in.Interval = check.CTMinInterval
		}
		if in.Type == "statuspage" {
			in.Interval = check.StatuspageMinInterval
		}
		if in.Type == "s3" {
			in.Interval = check.S3MinInterval
		}
		if in.Type == typeHTTPSteps {
			in.Interval = stepsMinInterval
		}
	}
	if in.RetryInterval == 0 {
		in.RetryInterval = in.Interval
	}
	// Zaman aşımı kullanan tipler (push sinyal bekler, grup alt monitörleri
	// okur; ikisi de zaman aşımı ve ters mod kullanmaz).
	usesTimeout := in.Type != check.TypePush && in.Type != check.TypeGroup && in.Type != check.TypeManual
	if in.Type == check.TypeManual {
		// Elle izleyicide tekrar deneme ve ters mod anlamsız: verilen durum hemen geçerli.
		in.MaxRetries, in.UpsideDown = 0, false
		in.RecoveryRetries = nil
		in.FlapChanges, in.FlapWindowMin = nil, nil
	}
	if in.Timeout == 0 {
		// Varsayılan: 30 sn ama aralığın yarısını geçmez (kontrol bir
		// sonraki kontrole kadar bitmeli).
		in.Timeout = min(30, max(1, in.Interval/2))
		if in.Type == "ct" {
			in.Timeout = 60 // crt.sh yavaş, denetim geçici hatada yeniden dener
		}
	}
	switch {
	case !between(in.Interval, store.MinIntervalSec, store.MaxIntervalSec):
		return store.Monitor{}, fmt.Errorf("Kontrol aralığı %d saniye ile 24 saat arasında olmalı", store.MinIntervalSec)
	case !between(in.RetryInterval, store.MinIntervalSec, store.MaxIntervalSec):
		return store.Monitor{}, fmt.Errorf("Tekrar deneme aralığı %d saniye ile 24 saat arasında olmalı", store.MinIntervalSec)
	case !between(in.MaxRetries, 0, 20):
		return store.Monitor{}, errors.New("Tekrar deneme sayısı 0-20 olmalı")
	case in.RecoveryRetries != nil && !between(*in.RecoveryRetries, 0, store.MaxRecoveryRetries):
		return store.Monitor{}, fmt.Errorf("Düzelme onayı 0-%d olmalı", store.MaxRecoveryRetries)
	case in.FlapChanges != nil && *in.FlapChanges != 0 && !between(*in.FlapChanges, store.MinFlapChanges, store.MaxFlapChanges):
		return store.Monitor{}, fmt.Errorf("Kararsızlık eşiği 0 (kapalı) ya da %d-%d değişim olmalı", store.MinFlapChanges, store.MaxFlapChanges)
	case in.FlapWindowMin != nil && *in.FlapWindowMin != 0 && !between(*in.FlapWindowMin, store.MinFlapWindowMin, store.MaxFlapWindowMin):
		return store.Monitor{}, fmt.Errorf("Kararsızlık penceresi %d-%d dakika olmalı", store.MinFlapWindowMin, store.MaxFlapWindowMin)
	case !between(in.Timeout, 1, 300):
		return store.Monitor{}, errors.New("Zaman aşımı 1-300 saniye olmalı")
	case in.Type == "rbl" && (in.Interval < check.RBLMinInterval || in.RetryInterval < check.RBLMinInterval):
		return store.Monitor{}, errors.New("RBL izleyicisinde kontrol aralığı en az 1 saat olmalı")
	case in.Type == "mailauth" && (in.Interval < check.MailAuthMinInterval || in.RetryInterval < check.MailAuthMinInterval):
		return store.Monitor{}, errors.New("E-posta alan adı izleyicisinde kontrol aralığı en az 1 saat olmalı")
	case in.Type == "snds" && (in.Interval < check.SNDSMinInterval || in.RetryInterval < check.SNDSMinInterval):
		return store.Monitor{}, errors.New("SNDS izleyicisinde kontrol aralığı en az 1 saat olmalı")
	case in.Type == "ct" && (in.Interval < check.CTMinInterval || in.RetryInterval < check.CTMinInterval):
		return store.Monitor{}, errors.New("Sertifika şeffaflığı izleyicisinde kontrol aralığı en az 1 saat olmalı")
	case in.Type == "statuspage" && (in.Interval < check.StatuspageMinInterval || in.RetryInterval < check.StatuspageMinInterval):
		return store.Monitor{}, errors.New("Dış durum sayfası izleyicisinde kontrol aralığı en az 5 dakika olmalı")
	case in.Type == "s3" && (in.Interval < check.S3MinInterval || in.RetryInterval < check.S3MinInterval):
		return store.Monitor{}, errors.New("S3 yedek tazeliği izleyicisinde kontrol aralığı en az 5 dakika olmalı")
	case in.Type == "mailrt" && (in.Interval < check.MailRTMinInterval || in.RetryInterval < check.MailRTMinInterval):
		return store.Monitor{}, errors.New("E-posta gidiş-dönüş izleyicisinde kontrol aralığı en az 5 dakika olmalı")
	case in.Type == typeHTTPSteps && (in.Interval < stepsMinInterval || in.RetryInterval < stepsMinInterval):
		return store.Monitor{}, fmt.Errorf("Çok adımlı HTTP izleyicisinde kontrol aralığı en az %d saniye olmalı", stepsMinInterval)
	case strict && usesTimeout && in.Timeout > in.Interval:
		// Kontroller sırayla yapılır; tekrar deneme aralığından uzun zaman
		// aşımı çakışma yaratmaz, yalnızca kontrol aralığını aşan reddedilir.
		return store.Monitor{}, errors.New("Zaman aşımı kontrol aralığından uzun olamaz")
	case !between(in.ResendEvery, 0, 10000):
		return store.Monitor{}, errors.New("Hatırlatma sıklığı 0-10000 olmalı")
	case in.UpsideDown && in.Type == check.TypePush:
		return store.Monitor{}, errors.New("Push monitöründe ters mod kullanılamaz")
	case !between(in.SlowMs, 0, 600000):
		return store.Monitor{}, errors.New("Yanıt süresi eşiği 0-600000 ms arasında olmalı")
	case !between(in.SlowChecks, 0, 100):
		return store.Monitor{}, errors.New("Yanıt süresi penceresi 1-100 kontrol olmalı")
	case in.SlowFactor != 0 && (in.SlowFactor < 1.2 || in.SlowFactor > 20):
		return store.Monitor{}, errors.New("Sapma katsayısı 1.2-20 arasında olmalı")
	case !between(in.SlowMinMs, 0, 600000):
		return store.Monitor{}, errors.New("Sapma için en az süre 0-600000 ms arasında olmalı")
	}
	if in.SlowChecks == 0 {
		in.SlowChecks = store.DefaultSlowChecks
	}
	cfg, err := checker.Normalize(in.Config)
	if err != nil {
		return store.Monitor{}, err
	}
	return store.Monitor{
		Name: in.Name, Type: in.Type, Description: in.Description, Active: true,
		Interval: in.Interval, RetryInterval: in.RetryInterval, MaxRetries: in.MaxRetries,
		Timeout: in.Timeout, ResendEvery: in.ResendEvery, UpsideDown: in.UpsideDown, Config: cfg,
		SlowMs: in.SlowMs, SlowChecks: in.SlowChecks, SlowFactor: in.SlowFactor, SlowMinMs: in.SlowMinMs,
		DomainExpiry:    in.DomainExpiry == nil || *in.DomainExpiry,
		RunbookURL:      runbook,
		RecoveryRetries: recovery,
		FlapChanges:     derefInt(in.FlapChanges),
		FlapWindowMin:   derefInt(in.FlapWindowMin),
	}, nil
}

// notificationIDs listeyi doğrular; nil ise varsayılan kanallar kullanılır.
func (s *Server) notificationIDs(r *http.Request, in *[]int64) ([]int64, error) {
	if in == nil {
		return s.store.DefaultNotificationIDs(r.Context())
	}
	exists, err := s.store.ExistingNotificationIDs(r.Context(), *in)
	if err != nil {
		return nil, err
	}
	for _, id := range *in {
		if !exists[id] {
			return nil, errors.New("Seçilen bildirim kanalı bulunamadı")
		}
	}
	return *in, nil
}

func (s *Server) createMonitor(w http.ResponseWriter, r *http.Request) {
	var in monitorInput
	if !readJSON(w, r, &in) {
		return
	}
	m, err := in.toMonitor(!s.relaxTimeoutRule)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.validateGroup(w, r, 0, m) {
		return
	}
	if !s.checkInternalContent(w, r, m, nil) {
		return
	}
	if in.ServerID != nil {
		m.ServerID = *in.ServerID
		if !s.validateMonitorServer(w, r, m.ServerID) {
			return
		}
	}
	if in.DependsOn != nil {
		m.DependsOn = *in.DependsOn
		if !s.validateDependsOn(w, r, 0, m.DependsOn) {
			return
		}
	}
	ids, err := s.notificationIDs(r, in.NotificationIDs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if m.Type == check.TypePush {
		m.PushToken = randomToken(24)
	}
	if err := s.store.CreateMonitor(r.Context(), &m, ids); err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.engine.Reload(r.Context(), m.ID); err != nil {
		s.log.Error("monitör başlatılamadı", "monitor", m.Name, "hata", err)
	}
	s.log.Info("monitör eklendi", "monitor", m.Name, "tip", m.Type)
	s.audit(r, store.User{}, "monitor.create", "monitor", m.ID, m.Name, m.Type)
	s.respondMonitor(w, r, m.ID, http.StatusCreated)
}

func (s *Server) respondMonitor(w http.ResponseWriter, r *http.Request, id int64, status int) {
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	views, err := s.buildViews(r, []store.Monitor{m})
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, status, views[0])
}

func (s *Server) updateMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	var in monitorInput
	if userFrom(r).APIKeyMobile {
		// Mobil istemci gelişmiş alanları göndermeyebilir: eksikler mevcut
		// kayıttan tamamlanır (P11). Web davranışı değişmez.
		if !s.readMobileMonitorInput(w, r, old, &in) {
			return
		}
	} else if !readJSON(w, r, &in) {
		return
	}
	if in.Type == old.Type {
		merged, err := mergeMonitorSecrets(in.Type, in.Config, old.Config)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		in.Config = merged
	}
	m, err := in.toMonitor(!s.relaxTimeoutRule)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.validateGroup(w, r, id, m) {
		return
	}
	if !s.checkInternalContent(w, r, m, &old) {
		return
	}
	links, err := s.store.MonitorNotificationIDs(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	var ids []int64
	if in.NotificationIDs == nil {
		// Alan gönderilmediyse mevcut bağlantılar korunur.
		ids = links[id]
	} else if ids, err = s.notificationIDs(r, in.NotificationIDs); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m.ID = id
	m.ServerID = old.ServerID
	if in.ServerID != nil {
		m.ServerID = *in.ServerID
		if !s.validateMonitorServer(w, r, m.ServerID) {
			return
		}
	}
	if in.RunbookURL == nil {
		m.RunbookURL = old.RunbookURL
	}
	if in.RecoveryRetries == nil && in.Type != check.TypeManual {
		m.RecoveryRetries = old.RecoveryRetries
	}
	if in.FlapChanges == nil && in.Type != check.TypeManual {
		m.FlapChanges = old.FlapChanges
	}
	if in.FlapWindowMin == nil && in.Type != check.TypeManual {
		m.FlapWindowMin = old.FlapWindowMin
	}
	m.DependsOn = old.DependsOn
	if in.DependsOn != nil {
		m.DependsOn = *in.DependsOn
		if !s.validateDependsOn(w, r, id, m.DependsOn) {
			return
		}
	}
	m.PushToken = old.PushToken
	if m.Type == check.TypePush && m.PushToken == "" {
		m.PushToken = randomToken(24)
	} else if m.Type != check.TypePush {
		m.PushToken = ""
	}

	// Hedef değiştiyse eski durum ve açık olay yeni hedefe ait değildir.
	targetChanged := m.Type != old.Type || engine.Target(m) != engine.Target(old)
	s.engine.Remove(id)
	s.incidentNote(r, id, store.EventEdited, targetChanged)
	if targetChanged {
		if err := s.closeMonitorIncidents(r, id); err != nil {
			s.dbError(w, err)
			return
		}
	}
	if err := s.store.UpdateMonitor(r.Context(), &m, ids, targetChanged); err != nil {
		s.engine.Reload(r.Context(), id) // kayıt başarısızsa eski hali çalışmaya devam etsin
		s.dbError(w, err)
		return
	}
	if err := s.engine.Reload(r.Context(), id); err != nil {
		s.log.Error("monitör yeniden başlatılamadı", "monitor", m.Name, "hata", err)
	}
	s.audit(r, store.User{}, "monitor.update", "monitor", id, m.Name, monitorChanges(old, m, links[id], ids))
	s.respondMonitor(w, r, id, http.StatusOK)
}

// monitorChanges işlem kaydı için değişen alanların listesi ("değişen: ad,
// zaman aşımı"); Türkçe saklanır, okunurken çevrilir (i18n.AuditDetail).
func monitorChanges(old, m store.Monitor, oldIDs, newIDs []int64) string {
	var changed []string
	add := func(cond bool, label string) {
		if cond {
			changed = append(changed, label)
		}
	}
	add(old.Name != m.Name, "ad")
	add(old.Type != m.Type, "tip")
	add(old.Description != m.Description, "açıklama")
	add(old.RunbookURL != m.RunbookURL, "runbook")
	add(old.Interval != m.Interval, "kontrol aralığı")
	add(old.RetryInterval != m.RetryInterval, "tekrar deneme aralığı")
	add(old.MaxRetries != m.MaxRetries, "tekrar deneme sayısı")
	add(old.RecoveryRetries != m.RecoveryRetries, "düzelme onayı")
	add(old.FlapChanges != m.FlapChanges || old.FlapWindowMin != m.FlapWindowMin, "kararsızlık algılama")
	add(old.Timeout != m.Timeout, "zaman aşımı")
	add(old.ResendEvery != m.ResendEvery, "hatırlatma sıklığı")
	add(old.UpsideDown != m.UpsideDown, "ters mod")
	add(old.SlowMs != m.SlowMs || old.SlowChecks != m.SlowChecks || old.SlowFactor != m.SlowFactor || old.SlowMinMs != m.SlowMinMs, "yanıt süresi eşiği")
	add(old.DomainExpiry != m.DomainExpiry, "alan adı uyarısı")
	add(!bytes.Equal(old.Config, m.Config), "ayarlar")
	add(!sameIDs(oldIDs, newIDs), "bildirim kanalları")
	if len(changed) == 0 {
		return "değişiklik yok"
	}
	return "değişen: " + strings.Join(changed, ", ")
}

// sameIDs iki kimlik listesi sırasız aynı mı?
func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[int64]bool, len(a))
	for _, x := range a {
		set[x] = true
	}
	for _, x := range b {
		if !set[x] {
			return false
		}
	}
	return true
}

func (s *Server) deleteMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	defer s.engine.JobsChanged() // silme yazıldıktan sonra: kontrol noktaları işi hemen bıraksın
	s.engine.Remove(id)
	if err := s.store.DeleteMonitor(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	s.afterMonitorDelete(r, id)
	s.audit(r, store.User{}, "monitor.delete", "monitor", id, old.Name, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) pauseMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	forMin, ok := pauseForMin(w, r)
	if !ok {
		return
	}
	defer s.engine.JobsChanged() // durdurma yazıldıktan sonra: kontrol noktaları işi hemen bıraksın
	s.engine.Remove(id)
	if err := s.store.SetMonitorActive(r.Context(), id, false); err != nil {
		s.dbError(w, err)
		return
	}
	detail := ""
	if forMin > 0 {
		until := time.Now().Add(time.Duration(forMin) * time.Minute).Unix()
		if err := s.store.SetMonitorPausedUntil(r.Context(), id, until); err != nil {
			s.dbError(w, err)
			return
		}
		detail = fmt.Sprintf("süre: %d dk", forMin)
	}
	// Durdurulan monitörün açık kesintisi kapanır; tekrar başlatıldığında
	// geçen süre kesinti sayılmaz.
	s.incidentNote(r, id, store.EventPaused, true)
	if err := s.closeMonitorIncidents(r, id); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "monitor.pause", "monitor", id, "", detail)
	s.respondMonitor(w, r, id, http.StatusOK)
}

func (s *Server) resumeMonitor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.SetMonitorActive(r.Context(), id, true); err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.engine.Reload(r.Context(), id); err != nil {
		s.log.Error("monitör başlatılamadı", "id", id, "hata", err)
	}
	s.audit(r, store.User{}, "monitor.resume", "monitor", id, "", "")
	s.respondMonitor(w, r, id, http.StatusOK)
}

// monitorSeries detay grafiği: 24 saat ham kayıt; 7/30 gün saatlik; 90 gün günlük.
func (s *Server) monitorSeries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	mon, err := s.store.GetMonitor(r.Context(), id)
	if err != nil || !visibleTo(userFrom(r)).can(id) {
		if err == nil {
			err = store.ErrNotFound
		}
		s.dbError(w, err)
		return
	}
	u := userFrom(r)
	now := s.now().Unix()
	rng := r.URL.Query().Get("range")
	switch rng {
	case "", "24h":
		beats, err := s.store.Beats(r.Context(), id, now-86400)
		if err != nil {
			s.dbError(w, err)
			return
		}
		type point struct {
			T int64  `json:"t"`
			S int    `json:"s"`
			P int64  `json:"p"`
			M string `json:"m,omitempty"`
		}
		lang := responseLang(w)
		pts := make([]point, len(beats))
		for i, b := range beats {
			pts[i] = point{T: b.Time, S: b.Status, P: b.PingMs}
			if b.Status != store.StatusUp {
				pts[i].M = displayMessage(u, lang, mon.Type, b.Status, b.Message) // başarılı kontrollerin mesajı gereksiz yük
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"range": "24h", "kind": "raw", "points": pts})
	case "7d", "30d", "90d":
		days := map[string]int64{"7d": 7, "30d": 30, "90d": 90}[rng]
		daily := rng == "90d"
		buckets, err := s.store.Series(r.Context(), id, now-days*86400, daily)
		if err != nil {
			s.dbError(w, err)
			return
		}
		kind := "hourly"
		if daily {
			kind = "daily"
		}
		p95, err := s.store.PingPercentile(r.Context(), id, now-days*86400, 0.95)
		if err != nil {
			s.dbError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"range": rng, "kind": kind, "points": buckets, "p95": p95})
	case "365d":
		// Takvim ısı haritası (ÜRÜN-90): yerel gün başına günlük özet, son 365 gün
		// (bugün dahil). p95 hesaplanmaz: bir yıllık yüzdelik pahalı, harita kullanmaz.
		buckets, err := s.store.Series(r.Context(), id, s.store.DayStarts(now, 365)[0], true)
		if err != nil {
			s.dbError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"range": rng, "kind": "daily", "points": buckets})
	default:
		writeError(w, http.StatusBadRequest, "Geçersiz aralık")
	}
}

// monitorBeats son kontroller tablosu: en yeni limit (varsayılan 50, en fazla
// 200) kontrol; zaman, sonuç, süre, mesaj ve konum. Mesajlar yanıt diline
// çevrilir, kısıtlı kullanıcıya hata ayrıntısı gösterilmez.
func (s *Server) monitorBeats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	mon, err := s.store.GetMonitor(r.Context(), id)
	if err != nil || !visibleTo(userFrom(r)).can(id) {
		if err == nil {
			err = store.ErrNotFound
		}
		s.dbError(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	beats, err := s.store.LastBeats(r.Context(), id, limit)
	if err != nil {
		s.dbError(w, err)
		return
	}
	type row struct {
		Time     int64  `json:"time"`
		Status   int    `json:"status"`
		PingMs   int64  `json:"ping_ms"` // -1: ölçüm yok
		Message  string `json:"message"`
		Location string `json:"location,omitempty"`
	}
	u, lang := userFrom(r), responseLang(w)
	out := make([]row, len(beats))
	for i, b := range beats {
		out[i] = row{Time: b.Time, Status: b.Status, PingMs: b.PingMs, Location: b.Location,
			Message: displayMessage(u, lang, mon.Type, b.Status, b.Message)}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) monitorIncidents(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.store.GetMonitor(r.Context(), id); err != nil || !visibleTo(userFrom(r)).can(id) {
		if err == nil {
			err = store.ErrNotFound
		}
		s.dbError(w, err)
		return
	}
	list, err := s.store.ListIncidents(r.Context(), store.IncidentFilter{MonitorID: id, Limit: 50})
	if err != nil {
		s.dbError(w, err)
		return
	}
	if u := userFrom(r); !canSeeConfig(u) {
		m, _ := s.store.GetMonitor(r.Context(), id)
		for k := range list {
			list[k].Cause = viewerMessage(u, m.Type, store.StatusDown, list[k].Cause)
		}
	}
	localizeIncidents(responseLang(w), list)
	writeJSON(w, http.StatusOK, list)
}

// contentChangeOn içerik/kayıt değişikliği izleme açık mı: http content_change
// (ÜRÜN-26b) ya da dns change_alert (ÜRÜN-42).
func contentChangeOn(typ string, cfg json.RawMessage) bool {
	var c struct {
		ContentChange bool `json:"content_change"`
		ChangeAlert   bool `json:"change_alert"`
	}
	if json.Unmarshal(cfg, &c) != nil {
		return false
	}
	switch typ {
	case "http":
		return c.ContentChange
	case "dns":
		return c.ChangeAlert
	}
	return false
}
