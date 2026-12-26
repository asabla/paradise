{{- define "paradise.portal.validate" -}}
{{- $portal := .Values.api.portal | default dict -}}
{{- $reader := or $portal.runReaderDSNSecret $portal.checkpointReaderDSNSecret -}}
{{- if and (not $portal.enabled) (or $reader $portal.workbenchMapConfigMap $portal.databaseCAConfigMap $portal.project) -}}
{{- fail "api.portal.enabled is required for portal configuration" -}}
{{- end -}}
{{- if and $reader (not $portal.project) -}}
{{- fail "api.portal.project is required for portal database readers" -}}
{{- end -}}
{{- if and (not $reader) (or $portal.project $portal.databaseCAConfigMap) -}}
{{- fail "api.portal.project and api.portal.databaseCAConfigMap require a portal database reader" -}}
{{- end -}}
{{- if and $portal.runReaderDSNSecret (eq $portal.runReaderDSNSecret $portal.checkpointReaderDSNSecret) -}}
{{- fail "portal database readers require distinct Secrets" -}}
{{- end -}}
{{- end -}}
