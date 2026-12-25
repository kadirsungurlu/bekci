package check

// Deneysel türler (SAĞLAM-3, 2026-12-23): gerçek servise karşı hiç
// denenmemiş, yalnız belgelenmiş yanıtları taklit eden test sunucularıyla
// doğrulanmış izleyici türleri. Tek kaynak bu listedir; API (GET
// /api/monitor-types), form tür seçicisi ve belge 07 buna göre "Deneysel"
// işareti gösterir. Bir tür gerçek serviste denenince buradan çıkarılır ve
// docs/TUR-DENEME.md tablosuna satır eklenir (TestDeneyselListe denetler).
var deneysel = map[string]bool{
	"amplify_job":          true,
	"artifactory":          true,
	"aws_acm":              true,
	"aws_apprunner":        true,
	"aws_autoscaling":      true,
	"aws_backup":           true,
	"aws_batch":            true,
	"aws_beanstalk":        true,
	"aws_cloudformation":   true,
	"aws_cloudwatch":       true,
	"aws_codebuild":        true,
	"aws_codedeploy":       true,
	"aws_codepipeline":     true,
	"aws_config":           true,
	"aws_datasync":         true,
	"aws_dms":              true,
	"aws_dynamodb":         true,
	"aws_ec2_status":       true,
	"aws_ecs":              true,
	"aws_efs":              true,
	"aws_eks":              true,
	"aws_elasticache":      true,
	"aws_elb_targets":      true,
	"aws_emr":              true,
	"aws_firehose":         true,
	"aws_fsx":              true,
	"aws_glue":             true,
	"aws_kms":              true,
	"aws_lambda":           true,
	"aws_mq":               true,
	"aws_msk":              true,
	"aws_mwaa":             true,
	"aws_network_firewall": true,
	"aws_rds":              true,
	"aws_rds_cluster":      true,
	"aws_redshift":         true,
	"aws_route53_health":   true,
	"aws_sagemaker":        true,
	"aws_secrets":          true,
	"aws_ses":              true,
	"aws_sqs":              true,
	"aws_stepfunctions":    true,
	"aws_storage_gateway":  true,
	"aws_tgw":              true,
	"aws_transfer":         true,
	"aws_vpn":              true,
	"aws_workspaces":       true,
	"awx":                  true,
	"azure_agents":         true,
	"bamboo_build":         true,
	"bitrise_build":        true,
	"buddy_pipeline":       true,
	"buildkite_agents":     true,
	"buildkite_build":      true,
	"cfpages_deploy":       true,
	"codemagic_build":      true,
	"cpanel":               true,
	"directadmin":          true,
	"doapp_deploy":         true,
	"doris":                true,
	"flyio_machines":       true,
	"fortigate":            true,
	"gcp_cloudbuild":       true,
	"gcp_cloudrun":         true,
	"gitlab":               true,
	"gitlab_runners":       true,
	"harness_pipeline":     true,
	"heroku_release":       true,
	"hestia":               true,
	"koyeb_deploy":         true,
	"mailcow":              true,
	"nagiosxi":             true,
	"netlify_deploy":       true,
	"northflank_build":     true,
	"octopus":              true,
	"omada":                true,
	"opnsense":             true,
	"ovirt":                true,
	"plesk":                true,
	"prtg":                 true,
	"railway_deploy":       true,
	"render_deploy":        true,
	"scalingo_deploy":      true,
	"semaphore_pipeline":   true,
	"sentry":               true,
	"snds":                 true,
	"spinnaker_pipeline":   true,
	"synology":             true,
	"tailscale":            true,
	"tgi":                  true,
	"triton":               true,
	"truenas":              true,
	"unifi":                true,
	"unraid":               true,
	"upsun_activity":       true,
	"vcenter":              true,
	"veeam":                true,
	"vercel_deployment":    true,
	"vllm":                 true,
	"xenorchestra":         true,
}

// Experimental tür gerçek serviste henüz denenmediyse true döner.
func Experimental(name string) bool { return deneysel[name] }

// ExperimentalTypes deneysel türlerin sıralı listesi.
func ExperimentalTypes() []string {
	out := make([]string, 0, len(deneysel))
	for _, k := range Types() {
		if deneysel[k] {
			out = append(out, k)
		}
	}
	return out
}
