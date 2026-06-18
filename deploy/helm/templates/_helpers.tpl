{{- define "codecamp-ide.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "codecamp-ide.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "codecamp-ide.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "codecamp-ide.labels" -}}
helm.sh/chart: {{ include "codecamp-ide.chart" . }}
{{ include "codecamp-ide.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "codecamp-ide.selectorLabels" -}}
app.kubernetes.io/name: {{ include "codecamp-ide.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "codecamp-ide.image" -}}
{{- printf "%s:%s" .Values.image.repository (default .Chart.AppVersion .Values.image.tag) -}}
{{- end -}}

{{/*
Name of the Secret holding DATABASE_URL. Uses the user's existing Secret when
set, otherwise the chart-managed Secret.
*/}}
{{- define "codecamp-ide.dbSecretName" -}}
{{- if .Values.database.existingSecret -}}
{{- .Values.database.existingSecret -}}
{{- else -}}
{{- include "codecamp-ide.fullname" . -}}
{{- end -}}
{{- end -}}

{{- define "codecamp-ide.dbSecretKey" -}}
{{- if .Values.database.existingSecret -}}
{{- .Values.database.existingSecretKey -}}
{{- else -}}
DATABASE_URL
{{- end -}}
{{- end -}}

{{- define "codecamp-ide.oidcSecretName" -}}
{{- if .Values.oidc.existingSecret -}}
{{- .Values.oidc.existingSecret -}}
{{- else -}}
{{- include "codecamp-ide.fullname" . -}}
{{- end -}}
{{- end -}}

{{- define "codecamp-ide.oidcSecretKey" -}}
{{- if .Values.oidc.existingSecret -}}
{{- .Values.oidc.existingSecretKey -}}
{{- else -}}
OIDC_CLIENT_SECRET
{{- end -}}
{{- end -}}

{{- define "codecamp-ide.seedSourceDir" -}}
{{- if .Values.course.subPath -}}
{{- printf "/course/%s" .Values.course.subPath -}}
{{- else -}}
/course
{{- end -}}
{{- end -}}
