package check

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"sync"
)

var turGCPOnce sync.Once
var turGCPPEM string

// turGCPAnahtar deneme hizmet hesabı anahtarı (anahtar bir kez üretilir).
func turGCPAnahtar(tokenURI string) string {
	turGCPOnce.Do(func() {
		k, _ := rsa.GenerateKey(rand.Reader, 2048)
		der, _ := x509.MarshalPKCS8PrivateKey(k)
		turGCPPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	})
	b, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "demo-proj-1", "private_key_id": "kid1",
		"private_key": turGCPPEM, "client_email": "bekci@demo-proj-1.iam.gserviceaccount.com", "token_uri": tokenURI,
	})
	return string(b)
}

// SAĞLAM-2b: ortak deneme ayarıyla kurulamayan türlere türe özel alanlar.
// Değer nil ise alan ortak ayardan silinir (ör. belirteç ile kullanıcı adı
// birlikte verilemeyen türler).
func turAyar(ty, u, host, port string) map[string]any {
	cfg := turDenemeAyari(u, host, port)
	for k, v := range turOzelAyar(ty, u, host, port) {
		if v == nil {
			delete(cfg, k)
		} else {
			cfg[k] = v
		}
	}
	return cfg
}

func turOzelAyar(ty, u, host, port string) map[string]any {
	const (
		hesap = "123456789012"
		uuid  = "12345678-1234-1234-1234-123456789012"
		arn   = "arn:aws:"
	)
	hp := host + ":" + port
	switch ty {
	case "amplify_job":
		return map[string]any{"app": "d1a2b3c4d5e6f7", "branch": "main"}
	case "appveyor_build":
		return map[string]any{"project": "hesap/proje"}
	case "arangodb", "nifi", "prom_targets", "zeebe":
		return map[string]any{"token": nil}
	case "elasticsearch":
		return map[string]any{"api_key": nil}
	case "argo_workflows":
		return map[string]any{"namespace": "argo"}
	case "aws_acm":
		return map[string]any{"certificate": arn + "acm:eu-west-1:" + hesap + ":certificate/" + uuid}
	case "aws_apprunner":
		return map[string]any{"service": arn + "apprunner:eu-west-1:" + hesap + ":service/web-api/0123456789abcdef0123456789abcdef"}
	case "aws_autoscaling":
		return map[string]any{"group": "web-asg"}
	case "aws_batch":
		return map[string]any{"job_queue": "kuyruk"}
	case "aws_beanstalk":
		return map[string]any{"environment": "web-prod"}
	case "aws_cloudformation":
		return map[string]any{"stack": "web-prod"}
	case "aws_cloudwatch":
		return map[string]any{"alarms": "alarm-1"}
	case "aws_codebuild":
		return map[string]any{"project": "web"}
	case "aws_codedeploy":
		return map[string]any{"application": "web", "group": "prod"}
	case "aws_codepipeline":
		return map[string]any{"pipeline": "web"}
	case "aws_datasync":
		return map[string]any{"task": arn + "datasync:eu-west-1:" + hesap + ":task/task-0123456789abcdef0"}
	case "aws_dms":
		return map[string]any{"task": "gorev"}
	case "aws_dynamodb":
		return map[string]any{"table": "tablo"}
	case "aws_ecs":
		return map[string]any{"cluster": "kume", "service": "web"}
	case "aws_efs":
		return map[string]any{"file_system": "fs-0123456789abcdef0"}
	case "aws_eks":
		return map[string]any{"cluster": "kume"}
	case "aws_elb_targets":
		return map[string]any{"target_group": arn + "elasticloadbalancing:eu-west-1:" + hesap + ":targetgroup/web/0123456789abcdef"}
	case "aws_emr":
		return map[string]any{"cluster": "j-ABCDEFGHIJKL"}
	case "aws_firehose":
		return map[string]any{"stream": "akis"}
	case "aws_fsx":
		return map[string]any{"file_system": "fs-0123456789abcdef0"}
	case "aws_glue":
		return map[string]any{"job": "is"}
	case "aws_kms":
		return map[string]any{"keys": "alias/web"}
	case "aws_lambda":
		return map[string]any{"function": "islev"}
	case "aws_mq":
		return map[string]any{"broker": "b-" + uuid}
	case "aws_msk":
		return map[string]any{"cluster": arn + "kafka:eu-west-1:" + hesap + ":cluster/kume/" + uuid + "-1"}
	case "aws_mwaa":
		return map[string]any{"environment": "ortam"}
	case "aws_network_firewall":
		return map[string]any{"firewall": "guvenlik-duvari"}
	case "aws_redshift":
		return map[string]any{"cluster": "kume"}
	case "aws_route53_health":
		return map[string]any{"health_check": uuid}
	case "aws_sagemaker":
		return map[string]any{"endpoint": "uc-nokta"}
	case "aws_secrets":
		return map[string]any{"secrets": "sir"}
	case "aws_sqs":
		return map[string]any{"queue": "https://sqs.eu-west-1.amazonaws.com/" + hesap + "/kuyruk"}
	case "aws_stepfunctions":
		return map[string]any{"state_machine": arn + "states:eu-west-1:" + hesap + ":stateMachine:makine"}
	case "aws_storage_gateway":
		return map[string]any{"gateways": "sgw-12345678"}
	case "aws_transfer":
		return map[string]any{"server": "s-0123456789abcdef0"}
	case "aws_workspaces":
		return map[string]any{"workspace": "ws-0123456789"}
	case "azure_agents":
		return map[string]any{"pool": "Default"}
	case "azure_pipeline":
		return map[string]any{"project": "proje", "pipeline": "derleme"}
	case "bamboo_build":
		return map[string]any{"plan": "PROJ-PLAN"}
	case "bitbucket_pipeline":
		return map[string]any{"repo": "alan/depo"}
	case "bitrise_build":
		return map[string]any{"app": "abc123def456"}
	case "buddy_pipeline":
		return map[string]any{"workspace": "alan", "project": "proje", "pipeline": "12"}
	case "buildkite_agents":
		return map[string]any{"org": "kurulus"}
	case "buildkite_build":
		return map[string]any{"org": "kurulus", "pipeline": "boru"}
	case "cfpages_deploy":
		return map[string]any{"account": "0123456789abcdef0123456789abcdef", "project": "site"}
	case "checkmk":
		return map[string]any{"url": u + "/mysite"}
	case "circleci_pipeline":
		return map[string]any{"project": "gh/kurulus/depo"}
	case "codemagic_build":
		return map[string]any{"app": "0123456789abcdef01234567"}
	case "concourse_job":
		return map[string]any{"team": "main", "pipeline": "boru", "job": "is"}
	case "coolify_deploy":
		return map[string]any{"app": "abcd1234efgh5678ijkl9012"}
	case "ct":
		return map[string]any{"domain": "ornek.com"}
	case "doapp_deploy":
		return map[string]any{"app": uuid}
	case "docker":
		return map[string]any{"container": "web"}
	case "dokploy_deploy":
		return map[string]any{"service": "abc123"}
	case "drone_build", "travis_build", "woodpecker_pipeline":
		return map[string]any{"repo": "sahip/ad"}
	case "flyio_machines":
		return map[string]any{"app": "uygulama", "region": nil}
	case "gitea_actions", "github_queue", "github_runners":
		return map[string]any{"owner": "kurulus", "repo": "depo"}
	case "github_workflow":
		return map[string]any{"owner": "kurulus", "repo": "depo", "workflow": "ci.yml"}
	case "gcp_cloudbuild", "gcp_cloudrun":
		return map[string]any{"project": "demo-proj-1", "location": "europe-west1", "service": "web", "credentials": turGCPAnahtar(u + "/token")}
	case "http_steps":
		return map[string]any{"steps": []map[string]any{{"name": "a", "method": "GET", "url": u}}}
	case "haproxy":
		return map[string]any{"url": u + "/stats"}
	case "ldap":
		return map[string]any{"bind_dn": "cn=admin,dc=ornek,dc=com", "password": "gizli"}
	case "snmp":
		return map[string]any{"oid": "1.3.6.1.2.1.1.3.0"}
	case "snds":
		return map[string]any{"key": "0123abcd-4567-89ef"}
	case "gitlab_pipeline":
		return map[string]any{"project": "grup/proje"}
	case "gitlab_runners":
		return map[string]any{"scope": "group", "id": "12"}
	case "gocd_pipeline":
		return map[string]any{"pipeline": "boru"}
	case "grpc":
		return map[string]any{"target": hp}
	case "harness_pipeline":
		return map[string]any{"account": "hesap", "org": "default", "project": "proje", "pipeline": "boru"}
	case "heroku_release":
		return map[string]any{"app": "uygulama"}
	case "jenkins_job":
		return map[string]any{"job": "is"}
	case "kafka":
		return map[string]any{"brokers": hp}
	case "koyeb_deploy":
		return map[string]any{"service": uuid}
	case "railway_deploy":
		return map[string]any{"service": uuid, "environment": uuid}
	case "kuma_status":
		return map[string]any{"slug": "durum"}
	case "listmonk":
		return map[string]any{"api_user": "x"}
	case "mailrt":
		return map[string]any{"smtp_host": host, "smtp_port": port, "imap_host": host, "imap_port": port, "from": "a@ornek.com", "to": "b@ornek.com", "imap_user": "x", "imap_password": "x"}
	case "mongodb":
		return map[string]any{"uri": "mongodb://" + hp}
	case "mosquitto":
		return map[string]any{"broker_url": "tcp://" + hp}
	case "mqtt":
		return map[string]any{"broker_url": "tcp://" + hp, "topic": "konu"}
	case "netlify_deploy":
		return map[string]any{"site": "site"}
	case "northflank_build":
		return map[string]any{"project": "proje", "service": "servis"}
	case "npm":
		return map[string]any{"email": "a@ornek.com"}
	case "omada":
		return map[string]any{"omadac_id": "x", "client_id": "x", "client_secret": "x"}
	case "pbs", "proxmox":
		return map[string]any{"token_id": "root@pam!bekci", "token_secret": uuid}
	case "render_deploy":
		return map[string]any{"service": "srv-abc123def456"}
	case "s3":
		return map[string]any{"bucket": "kova", "max_age_h": 24}
	case "scalingo_deploy":
		return map[string]any{"app": "uygulama"}
	case "semaphore_pipeline":
		return map[string]any{"project": "proje"}
	case "spinnaker_pipeline":
		return map[string]any{"application": "uygulama"}
	case "supabase":
		return map[string]any{"anon_key": "x"}
	case "teamcity_build":
		return map[string]any{"build_type": "Proje_Derleme"}
	case "upsun_activity":
		return map[string]any{"project": "abcdefghijklm"}
	case "vercel_deployment":
		return map[string]any{"project": "proje"}
	case "websocket":
		return map[string]any{"url": "ws://" + hp}
	}
	return nil
}
