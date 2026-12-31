{{- define "appliance-control-plane.imagePullSecrets" -}}
{{- with .Values.imagePullSecrets }}
imagePullSecrets:
{{- toYaml . | nindent 2 }}
{{- end }}
{{- end -}}

{{/*
Expand the name of the chart.
*/}}
{{- define "appliance-control-plane.name" -}}
{{- /* K8s resource basename: controlplane (not the chart/image name appliance-control-plane). */ -}}
{{- .Values.nameOverride | default "controlplane" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Create a fully qualified app name.
*/}}
{{- define "appliance-control-plane.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- include "appliance-control-plane.name" . -}}
{{- end -}}
{{- end -}}

{{/*
Namespace for controlplane Deployment/Service/PVC/keys (Helm release namespace).
*/}}
{{- define "appliance-control-plane.namespace" -}}
{{- .Values.namespace.name | default .Release.Namespace -}}
{{- end -}}

{{- define "appliance-control-plane.infraNamespace" -}}
{{- .Values.infraNamespace.name | default "ace-infra" -}}
{{- end -}}

{{- define "appliance-control-plane.messagingURL" -}}
{{- .Values.messaging.url | default (printf "nats://message-broker.%s.svc.cluster.local:4222" (include "appliance-control-plane.infraNamespace" .)) -}}
{{- end -}}

{{/*
Rollout slice gates. zonctl reuses the same chart artifact for multiple
releases, enabling only the set it is currently applying.
*/}}
{{- define "appliance-control-plane.aceSystemEnabled" -}}
{{- if and .Values.rollout .Values.rollout.aceSystem .Values.rollout.aceSystem.enabled -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.aceInfraEnabled" -}}
{{- if and .Values.rollout .Values.rollout.aceInfra .Values.rollout.aceInfra.enabled -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.aceAppsEnabled" -}}
{{- if and .Values.rollout .Values.rollout.aceApps .Values.rollout.aceApps.enabled -}}true{{- end -}}
{{- end -}}

{{/* Geo's Namespace and workload are owned by the dedicated ace-apps release.
     Keep the release-name check here as a final guard against stale/default
     values making another rollout slice claim ace-app-geo. */}}
{{- define "appliance-control-plane.geoWorkloadEnabled" -}}
{{- if and (eq .Release.Name "appliance-ace-apps") (eq (include "appliance-control-plane.aceAppsEnabled" .) "true") .Values.geo.enabled -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.aceAppCoreEnabled" -}}
{{- if and .Values.rollout .Values.rollout.aceAppCore .Values.rollout.aceAppCore.enabled -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.plaintextHTTPEnabled" -}}
{{- if has "plaintext-http" (.Values.config.enabledCapabilities | default (list)) -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.cloudflareHTTPOriginEnabled" -}}
{{- if eq (.Values.ingress.tlsTermination | default "traefik") "cloudflare" -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.uiCookieSecure" -}}
{{- if eq (include "appliance-control-plane.plaintextHTTPEnabled" .) "true" -}}false{{- else -}}{{ .Values.ui.config.cookieSecure }}{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.dnsSupportEnabled" -}}
{{- if and .Values.rollout .Values.rollout.dnsSupport .Values.rollout.dnsSupport.enabled -}}true{{- end -}}
{{- end -}}


{{/*
Namespace for operator-facing apps co-packaged with the control-plane chart:
ui-server, host-agent, automation-runtime, and channel-integration. Defaults to co-locating with
controlplane when appsNamespace.name is empty (single-namespace tests);
production injects ace-apps via zonctl.
*/}}
{{- define "appliance-control-plane.appsNamespace" -}}
{{- $apps := "" -}}
{{- if .Values.appsNamespace -}}
{{- $apps = .Values.appsNamespace.name | default "" -}}
{{- end -}}
{{- if $apps -}}
{{- $apps -}}
{{- else -}}
{{- include "appliance-control-plane.namespace" . -}}
{{- end -}}
{{- end -}}

{{/*
Whether apps are isolated in a namespace other than the controlplane.
*/}}
{{- define "appliance-control-plane.appsNamespaced" -}}
{{- if ne (include "appliance-control-plane.appsNamespace" .) (include "appliance-control-plane.namespace" .) -}}
true
{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.miniAppsNamespace" -}}
ace-apps-mini
{{- end -}}

{{/*
Namespace for shared application prerequisites such as authentication. The
installer uses ace-core in production; the chart default keeps rendering
and isolated chart tests self-contained.
*/}}
{{- define "appliance-control-plane.appCoreNamespace" -}}
{{- if .Values.appCoreNamespace -}}
{{- .Values.appCoreNamespace.name | default "ace-core" -}}
{{- else -}}
ace-core
{{- end -}}
{{- end -}}

{{/*
Cluster-local DNS name for a Service (optionally cross-namespace).
Args: list name namespace
*/}}
{{- define "appliance-control-plane.serviceDNS" -}}
{{- $name := index . 0 -}}
{{- $ns := index . 1 -}}
{{- printf "%s.%s.svc.cluster.local" $name $ns -}}
{{- end -}}

{{/*
Common labels.
*/}}
{{- define "appliance-control-plane.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Common labels for the UI component.
*/}}
{{- define "appliance-control-plane.uiLabels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.uiSelectorLabels" . }}
app.kubernetes.io/component: ui
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Common labels for the host-agent component.
*/}}
{{- define "appliance-control-plane.hostAgentLabels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.hostAgentSelectorLabels" . }}
app.kubernetes.io/component: host-agent
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Common labels for the automation runtime component.
*/}}
{{- define "appliance-control-plane.automationRuntimeLabels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.automationRuntimeSelectorLabels" . }}
app.kubernetes.io/component: automation-runtime
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Selector labels.
*/}}
{{- define "appliance-control-plane.instanceLabel" -}}
{{- .Values.identity.instance | default "appliance" -}}
{{- end -}}

{{- define "appliance-control-plane.selectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.name" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}

{{/*
Selector labels for the UI pod.
*/}}
{{- define "appliance-control-plane.uiSelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.uiServiceName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}

{{/*
Selector labels for the host-agent pod.
*/}}
{{- define "appliance-control-plane.hostAgentSelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.hostAgentName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}

{{/*
Selector labels for the automation-runtime pod.
*/}}
{{- define "appliance-control-plane.automationRuntimeSelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.automationRuntimeName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}

{{/*
ServiceAccount name.
*/}}
{{- define "appliance-control-plane.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- .Values.serviceAccount.name | default (include "appliance-control-plane.fullname" .) -}}
{{- else -}}
{{- .Values.serviceAccount.name | default "default" -}}
{{- end -}}
{{- end -}}

{{/*
Whether the control plane manages LAN DNS zone ConfigMap sync.
*/}}
{{- define "appliance-control-plane.dnsAdminEnabled" -}}
{{- if has "dns" (.Values.config.enabledCapabilities | default (list)) -}}true{{- else -}}false{{- end -}}
{{- end -}}

{{/*
Whether the control-plane ServiceAccount token must be mounted.
*/}}
{{- define "appliance-control-plane.serviceAccountTokenRequired" -}}
{{- if or (eq (include "appliance-control-plane.dnsAdminEnabled" .) "true") (has "inference" (.Values.config.enabledCapabilities | default (list))) -}}true{{- else -}}false{{- end -}}
{{- end -}}

{{/*
Image reference, preferring an explicit digest pin over a tag.
*/}}
{{- define "appliance-control-plane.image" -}}
{{- if .Values.image.digest -}}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest -}}
{{- else -}}
{{- printf "%s:%s" .Values.image.repository (.Values.image.tag | default .Chart.AppVersion) -}}
{{- end -}}
{{- end -}}

{{/*
UI image reference, preferring an explicit digest pin over a tag.
*/}}
{{- define "appliance-control-plane.uiImage" -}}
{{- if .Values.ui.image.digest -}}
{{- printf "%s@%s" .Values.ui.image.repository .Values.ui.image.digest -}}
{{- else -}}
{{- printf "%s:%s" .Values.ui.image.repository (.Values.ui.image.tag | default .Chart.AppVersion) -}}
{{- end -}}
{{- end -}}

{{/*
UI Deployment/Service name. Independent of controlplane fullname so pods are
ui-server-* rather than controlplane-ui-*.
*/}}
{{- define "appliance-control-plane.uiServiceName" -}}
{{- .Values.ui.nameOverride | default "ui-server" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Default UI -> control-plane public base URL (cluster DNS, works cross-namespace).
*/}}
{{- define "appliance-control-plane.uiControlPlaneBaseURL" -}}
{{- if .Values.ui.config.controlPlaneBaseURL -}}
{{- .Values.ui.config.controlPlaneBaseURL -}}
{{- else -}}
{{- printf "http://%s:%d" (include "appliance-control-plane.serviceDNS" (list (include "appliance-control-plane.fullname" .) (include "appliance-control-plane.namespace" .))) (.Values.service.publicPort | int) -}}
{{- end -}}
{{- end -}}

{{/*
Default UI -> control-plane internal base URL (cluster DNS, works cross-namespace).
*/}}
{{- define "appliance-control-plane.uiControlPlaneInternalBaseURL" -}}
{{- if .Values.ui.config.controlPlaneInternalBaseURL -}}
{{- .Values.ui.config.controlPlaneInternalBaseURL -}}
{{- else -}}
{{- printf "http://%s:%d" (include "appliance-control-plane.serviceDNS" (list (printf "%s-internal" (include "appliance-control-plane.fullname" .)) (include "appliance-control-plane.namespace" .))) (.Values.service.internalPort | int) -}}
{{- end -}}
{{- end -}}

{{/*
controlplane -> automation-runtime base URL.
*/}}
{{- define "appliance-control-plane.automationRuntimeBaseURL" -}}
{{- if .Values.automationRuntime.enabled -}}
{{- printf "http://%s:%d" (include "appliance-control-plane.serviceDNS" (list (include "appliance-control-plane.automationRuntimeName" .) (include "appliance-control-plane.appsNamespace" .))) (.Values.automationRuntime.service.port | int) -}}
{{- end -}}
{{- end -}}

{{/*
Host agent Deployment/Service name. Independent of controlplane fullname so
pods are host-agent-* rather than controlplane-host-agent-*.
*/}}
{{- define "appliance-control-plane.hostAgentName" -}}
{{- .Values.hostAgent.nameOverride | default "host-agent" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Automation Runtime Deployment/Service name.
*/}}
{{- define "appliance-control-plane.automationRuntimeName" -}}
automation-runtime
{{- end -}}

{{- define "appliance-control-plane.channelIntegrationName" -}}
channel-integration
{{- end -}}

{{- define "appliance-control-plane.channelIntegrationsEnabled" -}}
{{- if and .Values.channelIntegration.enabled (has "channel-integrations" (.Values.config.enabledCapabilities | default (list))) -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.commerceEnabled" -}}
{{- if and .Values.applicationServices.offeringSvc.enabled (has "commerce" (.Values.config.enabledCapabilities | default (list))) -}}true{{- end -}}
{{- end -}}

{{/* Offering foundation serves provider management as well as commerce. */}}
{{- define "appliance-control-plane.offeringEnabled" -}}
{{- if and .Values.applicationServices.offeringSvc.enabled (or (has "commerce" (.Values.config.enabledCapabilities | default (list))) (has "provider-management" (.Values.config.enabledCapabilities | default (list)))) -}}true{{- end -}}
{{- end -}}

{{/* Auth prerequisites are in another rollout slice, so do not gate on aceAppCore. */}}
{{- define "appliance-control-plane.customerOfferingEnabled" -}}
{{- if and (eq (include "appliance-control-plane.commerceEnabled" .) "true") (eq (include "appliance-control-plane.applicationIdentityEnabled" .) "true") .Values.applicationServices.auth.enabled (has "application-auth" (.Values.config.enabledCapabilities | default (list))) -}}true{{- end -}}
{{- end -}}

{{/* Standalone mini-apps use the application foundation independently of commerce and Geo. */}}
{{- define "appliance-control-plane.applicationRoutesAvailable" -}}
{{- if and (eq (include "appliance-control-plane.offeringEnabled" .) "true") (eq (include "appliance-control-plane.providerManagementEnabled" .) "true") (eq (include "appliance-control-plane.applicationIdentityEnabled" .) "true") .Values.applicationServices.auth.enabled (has "application-auth" (.Values.config.enabledCapabilities | default (list))) -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.miniAppsEnabled" -}}
{{- if and .Values.miniApps .Values.ingress.enabled .Values.ingress.forwardAuth.enabled (eq (include "appliance-control-plane.applicationRoutesAvailable" .) "true") -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.providerAppBindings" -}}
{{- $bindings := .Files.Get "files/provider-app-bindings.json" | mustFromJson -}}
{{- if eq (include "appliance-control-plane.miniAppsEnabled" .) "true" -}}
{{- range .Values.miniApps -}}
{{- $app := . -}}
{{- if hasKey $bindings $app.id -}}
{{- $binding := get $bindings $app.id -}}
{{- range $binding.audiences -}}
{{- if not (has . $app.audiences) -}}
{{- fail (printf "provider app %s requires the %s audience" $app.id .) -}}
{{- end -}}
{{- end -}}
{{- $_ := set $binding "installed" true -}}
{{- if and $binding.officeSince (semverCompare (printf ">= %s" $binding.officeSince) $app.version) -}}
{{- $_ := set $binding "office" true -}}
{{- end -}}
{{- if and $binding.operatorOfficeSince (semverCompare (printf ">= %s" $binding.operatorOfficeSince) $app.version) -}}
{{- $_ := set $binding "operatorOffice" true -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- toJson $bindings -}}
{{- end -}}

{{- define "appliance-control-plane.providerAppContextEnabled" -}}
{{- $enabled := false -}}
{{- range (include "appliance-control-plane.providerAppBindings" . | mustFromJson) -}}
{{- if .installed -}}{{- $enabled = true -}}{{- end -}}
{{- end -}}
{{- if $enabled -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.miniAppNavigation" -}}
{{- $navigation := list -}}
{{- if eq (include "appliance-control-plane.miniAppsEnabled" .) "true" -}}
{{- range .Values.miniApps -}}
{{- $navigation = append $navigation (pick . "id" "title" "audiences") -}}
{{- end -}}
{{- end -}}
{{- toJson $navigation -}}
{{- end -}}

{{/* Always replace browser-supplied identity headers, even with custom lists. */}}
{{- define "appliance-control-plane.trustedAuthResponseHeaders" -}}
{{- toYaml (uniq (concat (.Values.ingress.forwardAuth.responseHeaders | default (list)) (list "X-Appliance-Operator-User-ID" "X-Appliance-Operator-Account-ID" "X-Appliance-Username" "X-Appliance-Auth-Domain" "X-Appliance-Auth-Method" "X-Appliance-Scopes" "X-Appliance-Roles" "X-Appliance-Auth-Audience"))) -}}
{{- end -}}

{{- define "appliance-control-plane.providerManagementEnabled" -}}
{{- if and .Values.applicationServices.providerSvc.enabled (has "provider-management" (.Values.config.enabledCapabilities | default (list))) -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.identityName" -}}identity{{- end -}}
{{- define "appliance-control-plane.applicationIdentityEnabled" -}}
{{- if and .Values.applicationServices.identity.enabled (has "application-identity" (.Values.config.enabledCapabilities | default (list))) -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.applicationAuthEnabled" -}}
{{- if and (eq (include "appliance-control-plane.aceAppCoreEnabled" .) "true") .Values.applicationServices.auth.enabled (has "application-auth" (.Values.config.enabledCapabilities | default (list))) -}}true{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.authServiceName" -}}auth-service{{- end -}}

{{- define "appliance-control-plane.authServiceSelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.authServiceName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}

{{- define "appliance-control-plane.authServiceLabels" -}}
{{ include "appliance-control-plane.authServiceSelectorLabels" . }}
app.kubernetes.io/component: application-auth
app.kubernetes.io/part-of: appliance
{{- end -}}
{{- define "appliance-control-plane.applicationIdentityOrigin" -}}
{{- .Values.applicationServices.identity.origin | default (.Values.config.publicOrigin | default .Values.config.canonicalOrigin) -}}
{{- end -}}
{{- define "appliance-control-plane.providerIdentityOrigin" -}}
{{- if .Values.applicationServices.identity.providerOrigin -}}
{{- .Values.applicationServices.identity.providerOrigin -}}
{{- else if .Values.applicationServices.providerSvc.ingress.host -}}
{{- printf "https://%s" .Values.applicationServices.providerSvc.ingress.host -}}
{{- else -}}
{{- include "appliance-control-plane.applicationIdentityOrigin" . -}}
{{- end -}}
{{- end -}}
{{- define "appliance-control-plane.applicationIdentitySelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.identityName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}
{{- define "appliance-control-plane.applicationIdentityLabels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.applicationIdentitySelectorLabels" . }}
app.kubernetes.io/component: identity
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "appliance-control-plane.offeringSvcName" -}}offering-svc{{- end -}}
{{- define "appliance-control-plane.offeringSvcSelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.offeringSvcName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}
{{- define "appliance-control-plane.offeringSvcLabels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.offeringSvcSelectorLabels" . }}
app.kubernetes.io/component: application-service
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "appliance-control-plane.providerSvcName" -}}provider-svc{{- end -}}
{{- define "appliance-control-plane.providerSvcSelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.providerSvcName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}
{{- define "appliance-control-plane.providerSvcLabels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.providerSvcSelectorLabels" . }}
app.kubernetes.io/component: provider-service
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "appliance-control-plane.channelIntegrationSelectorLabels" -}}
app.kubernetes.io/name: {{ include "appliance-control-plane.channelIntegrationName" . }}
app.kubernetes.io/instance: {{ include "appliance-control-plane.instanceLabel" . }}
{{- end -}}

{{- define "appliance-control-plane.channelIntegrationLabels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "appliance-control-plane.channelIntegrationSelectorLabels" . }}
app.kubernetes.io/component: channel-integration
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{/*
Automation Runtime PVC name (own SQLite store; never share the control-plane PVC).
*/}}
{{- define "appliance-control-plane.automationRuntimeClaimName" -}}
{{- printf "%s-data" (include "appliance-control-plane.automationRuntimeName" .) -}}
{{- end -}}

{{/*
ForwardAuth middleware name.
*/}}
{{- define "appliance-control-plane.forwardAuthMiddlewareName" -}}
{{- printf "%s-forward-auth" (include "appliance-control-plane.fullname" .) -}}
{{- end -}}

{{- define "appliance-control-plane.providerForwardAuthMiddlewareName" -}}
{{- printf "%s-provider-forward-auth" (include "appliance-control-plane.fullname" .) -}}
{{- end -}}

{{- /* Apply transport failover only when the backend has multiple replicas.
     Raw route declarations carry local policy fields that are stripped before
     serialization. Retry the backend only after the original auth/path
     middleware chain. A safe read route outranks its original route by one;
     write methods retain the original match, middleware and priority.
     Fast and static reads also use a bounded response-header timeout. */ -}}
{{- define "appliance-control-plane.ingressRoutePolicy" -}}
{{- $root := .root -}}
{{- $routes := list -}}
{{- $retry := dict "name" (printf "%s-read-retry" (include "appliance-control-plane.fullname" $root)) "namespace" (include "appliance-control-plane.namespace" $root) -}}
{{- $fastRetry := dict "name" (printf "%s-fast-read-retry" (include "appliance-control-plane.fullname" $root)) "namespace" (include "appliance-control-plane.namespace" $root) -}}
{{- $fastTransport := printf "%s-%s-fast-read@kubernetescrd" (include "appliance-control-plane.namespace" $root) (include "appliance-control-plane.fullname" $root) -}}
{{- range .routes -}}
{{- $replicas := get . "haReplicas" | default 1 | int -}}
{{- $readRetry := get . "readRetry" | default "" -}}
{{- $readMatch := get . "readRetryMatch" | default "" -}}
{{- $_ := unset . "haReplicas" -}}
{{- $_ := unset . "readRetry" -}}
{{- $_ := unset . "readRetryMatch" -}}
{{- if gt $replicas 1 -}}
{{- range .services -}}
{{- $_ := set . "passiveHealthCheck" (dict "failureWindow" "10s" "maxFailedAttempts" 2) -}}
{{- end -}}
{{- if eq $readRetry "static" -}}
{{- range .services -}}
{{- $_ := set . "serversTransport" $fastTransport -}}
{{- end -}}
{{- $_ := set . "middlewares" (append (.middlewares | default list) $fastRetry) -}}
{{- else if or (eq $readRetry "methods") (eq $readRetry "fast") -}}
{{- $read := deepCopy . -}}
{{- $match := printf "(%s) && (Method(`GET`) || Method(`HEAD`))" .match -}}
{{- if $readMatch -}}
{{- $match = printf "%s && (%s)" $match $readMatch -}}
{{- end -}}
{{- $_ := set $read "match" $match -}}
{{- $priority := get . "priority" | default (len .match) | int -}}
{{- $_ := set $read "priority" (add $priority 1) -}}
{{- if eq $readRetry "fast" -}}
{{- range $read.services -}}
{{- $_ := set . "serversTransport" $fastTransport -}}
{{- end -}}
{{- $_ := set $read "middlewares" (append (.middlewares | default list) $fastRetry) -}}
{{- else -}}
{{- $_ := set $read "middlewares" (append (.middlewares | default list) $retry) -}}
{{- end -}}
{{- $routes = append $routes $read -}}
{{- end -}}
{{- end -}}
{{- $routes = append $routes . -}}
{{- end -}}
{{- toYaml $routes -}}
{{- end -}}

{{- define "appliance-control-plane.ingressReadRetryEnabled" -}}
{{- $enabled := false -}}
{{- range list "controlplane" "ui-server" "application-identity" "provider-svc" "offering-svc" -}}
{{- if gt (include "appliance-control-plane.workloadReplicas" (dict "root" $ "name" .) | int) 1 -}}
{{- $enabled = true -}}
{{- end -}}
{{- end -}}
{{- if and (gt ($.Values.miniAppReplicas | int) 1) (gt (len $.Values.miniApps) 0) -}}
{{- $enabled = true -}}
{{- end -}}
{{- $enabled -}}
{{- end -}}

{{- define "appliance-control-plane.ingressRouteRules" -}}
{{- $hostMatch := "" }}
{{- if .Values.ingress.host }}
{{- $hostMatch = printf "Host(`%s`) && " .Values.ingress.host }}
{{- end }}
- match: {{ printf "%s(PathPrefix(`/api/v1`) || PathPrefix(`/mcp`) || PathPrefix(`/ai/v1`) || PathPrefix(`/inference/v1`) || PathPrefix(`/video/v1`))" $hostMatch }}
  kind: Rule
  priority: 100
  haReplicas: {{ include "appliance-control-plane.workloadReplicas" (dict "root" . "name" "controlplane") }}
  readRetry: fast
  readRetryMatch: Path(`/api/v1/auth/session`)
  services:
    - name: {{ include "appliance-control-plane.fullname" . }}
      port: {{ .Values.service.publicPort }}
{{- if eq (include "appliance-control-plane.applicationIdentityEnabled" .) "true" }}
- match: {{ printf "%sPathPrefix(`/api/app/`)" $hostMatch }}
  kind: Rule
  priority: 105
  haReplicas: {{ include "appliance-control-plane.workloadReplicas" (dict "root" . "name" "application-identity") }}
  readRetry: methods
  services:
    - name: {{ include "appliance-control-plane.identityName" . }}
      {{- if include "appliance-control-plane.appsNamespaced" . }}
      namespace: {{ include "appliance-control-plane.appsNamespace" . }}
      {{- end }}
      port: {{ .Values.applicationServices.identity.service.port }}
{{- end }}
{{- if .Values.ingress.webUIEnabled }}
- match: {{ printf "%sPathPrefix(`/webui`)" $hostMatch }}
  kind: Rule
  priority: 110
  services:
    - name: inference-gateway-open-webui-gateway
      namespace: inference
      port: 8081
{{- end }}
{{- if .Values.ui.enabled }}
- match: {{ printf "%sPathPrefix(`/`) && !Path(`/api`) && !PathPrefix(`/api/`) && !PathPrefix(`/mcp`) && !PathPrefix(`/ai`) && !PathPrefix(`/inference`) && !PathPrefix(`/video`) && !PathPrefix(`/webui`) && !PathPrefix(`/v2`)" $hostMatch }}
  kind: Rule
  priority: 1
  haReplicas: {{ include "appliance-control-plane.workloadReplicas" (dict "root" . "name" "ui-server") }}
  readRetry: fast
  services:
    - name: {{ include "appliance-control-plane.uiServiceName" . }}
      {{- if include "appliance-control-plane.appsNamespaced" . }}
      namespace: {{ include "appliance-control-plane.appsNamespace" . }}
      {{- end }}
      port: {{ .Values.ui.service.port }}
{{- end }}
{{- end -}}

{{- define "appliance-control-plane.podNodeName" -}}
{{- if .Values.placement.nodeName }}
      nodeSelector:
        kubernetes.io/hostname: {{ .Values.placement.nodeName | quote }}
{{- end }}
{{- end -}}

{{- define "appliance-control-plane.pvNodeAffinity" -}}
{{- if .Values.placement.nodeName }}
  nodeAffinity:
    required:
      nodeSelectorTerms:
        - matchExpressions:
            - key: kubernetes.io/hostname
              operator: In
              values:
                - {{ .Values.placement.nodeName | quote }}
{{- end }}
{{- end -}}

{{- /* Application replica bounds are enforced by the signed chart schema. */ -}}
{{- define "appliance-control-plane.workloadReplicas" -}}
{{- if hasKey . "replicas" -}}
{{- .replicas -}}
{{- else -}}
{{- $override := get .root.Values.workloads .name | default dict -}}
{{- get $override "replicas" | default 1 -}}
{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.workloadPlacement" -}}
{{- $replicas := include "appliance-control-plane.workloadReplicas" . | int -}}
{{- $nodes := .root.Values.placement.replicaNodes -}}
{{- $managed := and .root.Values.database.postgres.cnpg.enabled .root.Values.blobStorage.retainedStorage -}}
{{- if or (gt $replicas 1) (and $managed (gt (len $nodes) 0)) -}}
{{- if not .root.Values.database.postgres.cnpg.enabled -}}
{{- fail "multiple application replicas require CNPG" -}}
{{- end -}}
{{- if lt (len $nodes) $replicas -}}
{{- fail (printf "workload %s requires at least %d eligible inventory servers" .name $replicas) -}}
{{- end }}
affinity:
  nodeAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      nodeSelectorTerms:
        - matchExpressions:
            - key: kubernetes.io/hostname
              operator: In
              values: {{ $nodes | toJson }}
  {{- if gt $replicas 1 }}
  podAntiAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      - topologyKey: kubernetes.io/hostname
        labelSelector:
          matchLabels:
            {{- .labels | nindent 12 }}
  {{- end }}
{{- else if and .pin .root.Values.placement.nodeName }}
nodeSelector:
  kubernetes.io/hostname: {{ .root.Values.placement.nodeName | quote }}
{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.workloadStrategy" -}}
{{- if gt (include "appliance-control-plane.workloadReplicas" . | int) 1 }}
strategy:
  type: RollingUpdate
  rollingUpdate:
    maxSurge: 0
    maxUnavailable: 1
{{- else if eq .name "ui-server" }}
strategy:
  type: Recreate
{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.workloadDisruptionBudget" -}}
{{- if gt (include "appliance-control-plane.workloadReplicas" . | int) 1 }}
---
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: {{ .deployment }}
  namespace: {{ .namespace }}
spec:
  maxUnavailable: 1
  selector:
    matchLabels:
      {{- .labels | nindent 6 }}
{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.workloadResources" -}}
{{- $override := get .root.Values.workloads .name | default dict -}}
{{- toYaml (get $override "resources" | default .resources) -}}
{{- end -}}

{{- define "appliance-control-plane.embeddedPostgresEnabled" -}}
{{- if or .Values.database.postgres.local.enabled .Values.database.postgres.cnpg.enabled -}}true{{- else -}}false{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.postgresSelectorLabels" -}}
{{- if .Values.database.postgres.cnpg.enabled -}}
cnpg.io/cluster: platform-postgres-ha
{{- else -}}
app.kubernetes.io/name: platform-postgres
{{- end -}}
{{- end -}}

{{- define "appliance-control-plane.postgresConnectionSecret" -}}
{{- $existing := lookup "v1" "Secret" .namespace .name -}}
{{- $password := "" -}}
{{- if $existing -}}
{{- $password = required "PostgreSQL connection Secret is missing password" (index $existing.data "password") -}}
{{- else -}}
{{- $password = randAlphaNum 40 | b64enc -}}
{{- end -}}
{{- $dsn := printf "postgresql://%s:%s@%s.%s.svc.cluster.local:5432/%s?sslmode=%s&connect_timeout=3&target_session_attrs=read-write" .username ($password | b64dec) .service .namespace .database .sslmode | b64enc -}}
---
apiVersion: v1
kind: Secret
metadata:
  name: {{ .name }}
  namespace: {{ .namespace }}
  {{- if .cnpg }}
  labels:
    cnpg.io/reload: "true"
  {{- end }}
type: {{ ternary "kubernetes.io/basic-auth" "Opaque" .cnpg }}
data:
  {{- if or .cnpg .includeUsername }}
  username: {{ .username | b64enc }}
  {{- end }}
  password: {{ $password }}
  dsn: {{ $dsn }}
{{- end -}}

{{/* Stable node-specific services. The canonical name remains the bootstrap host. */}}
{{- define "appliance-control-plane.hostAgentInstances" -}}
{{- $primary := .Values.placement.nodeName -}}
{{- $name := include "appliance-control-plane.hostAgentName" . -}}
{{- $instances := list (dict "name" $name "node" $primary) -}}
{{- if .Values.hostAgent.perNode -}}
{{- range .Values.placement.replicaNodes -}}
{{- if ne . $primary -}}
{{- $instances = append $instances (dict "name" (printf "host-agent-%s" (sha256sum . | trunc 12)) "node" .) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $instances | toJson -}}
{{- end -}}

{{- define "appliance-control-plane.hostAgentTargets" -}}
{{- $targets := dict -}}
{{- if .Values.hostAgent.enabled -}}
{{- $namespace := include "appliance-control-plane.appsNamespace" . -}}
{{- $port := .Values.hostAgent.service.port | int -}}
{{- range (include "appliance-control-plane.hostAgentInstances" . | fromJsonArray) -}}
{{- if .node -}}
{{- $_ := set $targets .node (printf "http://%s:%d" (include "appliance-control-plane.serviceDNS" (list .name $namespace)) $port) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $targets | toJson -}}
{{- end -}}

{{/* Select a recovery cadence with the same nominal failure window for every workload. */}}
{{- define "appliance-control-plane.dependencyReadinessTiming" -}}
{{- $ha := eq .Values.availability "ha" -}}
periodSeconds: {{ ternary 2 3 $ha }}
timeoutSeconds: 2
failureThreshold: {{ ternary 3 2 $ha }}
{{- end -}}
