{{- define "paradise.name" -}}
{{- .Release.Name | trunc 48 | trimSuffix "-" -}}
{{- end -}}
{{- define "paradise.security" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities: {drop: ["ALL"]}
{{- end -}}
