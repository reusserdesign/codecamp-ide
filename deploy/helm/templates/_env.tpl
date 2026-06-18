{{/*
Common container env shared by the serving Deployment and the migrate/seed Job.
*/}}
{{- define "codecamp-ide.env" -}}
- name: PORT
  value: "8080"
- name: DATABASE_URL
  valueFrom:
    secretKeyRef:
      name: {{ include "codecamp-ide.dbSecretName" . }}
      key: {{ include "codecamp-ide.dbSecretKey" . }}
- name: ADMIN_EMAILS
  value: {{ .Values.adminEmails | quote }}
{{- with .Values.sessionTTL }}
- name: SESSION_TTL
  value: {{ . | quote }}
{{- end }}
{{- if .Values.course.gitRepo }}
- name: SEED_SOURCE_DIR
  value: {{ include "codecamp-ide.seedSourceDir" . | quote }}
{{- end }}
{{- if .Values.oidc.enabled }}
- name: OIDC_CLIENT_ID
  value: {{ .Values.oidc.clientId | quote }}
- name: OIDC_PROVIDER_NAME
  value: {{ .Values.oidc.providerName | quote }}
- name: OIDC_CLIENT_SECRET
  valueFrom:
    secretKeyRef:
      name: {{ include "codecamp-ide.oidcSecretName" . }}
      key: {{ include "codecamp-ide.oidcSecretKey" . }}
{{- with .Values.oidc.redirectUri }}
- name: OIDC_REDIRECT_URI
  value: {{ . | quote }}
{{- end }}
{{- with .Values.oidc.discoveryUrl }}
- name: OIDC_DISCOVERY_URL
  value: {{ . | quote }}
{{- end }}
{{- with .Values.oidc.scopes }}
- name: OIDC_SCOPES
  value: {{ . | quote }}
{{- end }}
{{- with .Values.oidc.allowedHosts }}
- name: OIDC_ALLOWED_HOSTS
  value: {{ . | quote }}
{{- end }}
- name: OIDC_ALLOW_UNVERIFIED_EMAIL
  value: {{ .Values.oidc.allowUnverifiedEmail | quote }}
{{- end }}
{{- end -}}

{{/*
initContainer that clones the operator's course repo into the shared emptyDir.
Rendered only when course.gitRepo is set.
*/}}
{{- define "codecamp-ide.courseInit" -}}
- name: fetch-course
  image: {{ .Values.course.gitImage | quote }}
  command: ["sh", "-c"]
  args:
    - |
      set -e
      rm -rf /course/*
      git clone --depth 1 {{ if .Values.course.gitRef }}--branch "$COURSE_REF" {{ end }}"$COURSE_REPO" /course
  env:
    - name: COURSE_REPO
      value: {{ .Values.course.gitRepo | quote }}
    {{- with .Values.course.gitRef }}
    - name: COURSE_REF
      value: {{ . | quote }}
    {{- end }}
  volumeMounts:
    - name: course
      mountPath: /course
{{- end -}}

{{- define "codecamp-ide.courseVolume" -}}
- name: course
  emptyDir: {}
{{- end -}}

{{- define "codecamp-ide.courseVolumeMount" -}}
- name: course
  mountPath: /course
{{- end -}}
