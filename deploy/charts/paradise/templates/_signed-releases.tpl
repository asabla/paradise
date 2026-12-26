{{- define "paradise.signedReleases.validate" -}}
{{- $api := .Values.api -}}
{{- $release := $api.signedReleases | default dict -}}
{{- if not $release.project -}}
  {{- if or $release.trustConfigMap $release.certificateStores $release.portalOrigin $release.reviewKeySecret $release.promotionDSNSecret $release.rollbackDSNSecret $release.routingCAConfigMap $release.gateReviews -}}
    {{- fail "api.signedReleases.project is required for signed release configuration" -}}
  {{- end -}}
{{- else -}}
  {{- if not (and $api.auditDSNSecret $release.trustConfigMap $release.certificateStores) -}}
    {{- fail "signed releases require the audit Secret, trust ConfigMap and at least one certificate store" -}}
  {{- end -}}
  {{- $portal := $api.portal | default dict -}}
  {{- if or $release.portalOrigin $release.reviewKeySecret $release.promotionDSNSecret -}}
    {{- if not (and $portal.enabled $release.portalOrigin $release.reviewKeySecret) -}}
      {{- fail "browser publishing and candidate promotion require the enabled portal, HTTPS origin and review key Secret" -}}
    {{- end -}}
  {{- end -}}
  {{- if and $release.gateReviews (not $release.promotionDSNSecret) -}}
    {{- fail "api.signedReleases.gateReviews requires a promotion DSN Secret" -}}
  {{- end -}}
  {{- if and $release.routingCAConfigMap (not (or $release.promotionDSNSecret $release.rollbackDSNSecret)) -}}
    {{- fail "api.signedReleases.routingCAConfigMap requires a routing DSN Secret" -}}
  {{- end -}}
  {{- $credentials := compact (list $api.auditDSNSecret $release.reviewKeySecret $release.promotionDSNSecret $release.rollbackDSNSecret $portal.runReaderDSNSecret $portal.checkpointReaderDSNSecret) -}}
  {{- if ne (len $credentials) (len (uniq $credentials)) -}}
    {{- fail "signed releases require separate audit, review, routing and portal reader Secrets" -}}
  {{- end -}}
{{- end -}}
{{- end -}}

{{- define "paradise.signedReleases.args" -}}
{{- $release := . -}}
- {{ printf "--deployment-project=%s" $release.project | quote }}
- --deployment-trust-policy=/etc/paradise/release/rules.json
- --deployment-trust-dir=/etc/paradise/release
{{- if $release.portalOrigin }}
- {{ printf "--portal-origin=%s" $release.portalOrigin | quote }}
- --portal-review-key-file=/etc/paradise/review/key
{{- end }}
{{- range $operation, $secret := dict "promotion" $release.promotionDSNSecret "rollback" $release.rollbackDSNSecret }}
{{- if $secret }}
- {{ printf "--%s-database-file=/etc/paradise/routing/%s/dsn" $operation $operation | quote }}
{{- end }}
{{- end }}
{{- if $release.gateReviews }}
- --portal-gate-reviews
{{- end }}
{{- end -}}

{{- define "paradise.signedReleases.mounts" -}}
{{- $release := . -}}
- {name: release-trust, mountPath: /etc/paradise/release/rules.json, subPath: rules.json, readOnly: true}
{{- range $store, $keys := $release.certificateStores }}
{{- range $key := $keys }}
- {name: release-trust, mountPath: {{ printf "/etc/paradise/release/truststore/x509/ca/%s/%s" $store $key | quote }}, subPath: {{ $key | quote }}, readOnly: true}
{{- end }}
{{- end }}
{{- if $release.reviewKeySecret }}
- {name: portal-review-key, mountPath: /etc/paradise/review, readOnly: true}
{{- end }}
{{- range $operation, $secret := dict "promotion" $release.promotionDSNSecret "rollback" $release.rollbackDSNSecret }}
{{- if $secret }}
- {name: routing-{{ $operation }}, mountPath: /etc/paradise/routing/{{ $operation }}, readOnly: true}
{{- end }}
{{- end }}
{{- if $release.routingCAConfigMap }}
- {name: routing-ca, mountPath: /etc/paradise/routing/ca, readOnly: true}
{{- end }}
{{- end -}}

{{- define "paradise.signedReleases.volumes" -}}
{{- $release := . -}}
- name: release-trust
  configMap:
    name: {{ $release.trustConfigMap | quote }}
    items:
      - {key: rules.json, path: rules.json}
      {{- $keys := list -}}
      {{- range $store, $certificates := $release.certificateStores -}}
        {{- $keys = concat $keys $certificates -}}
      {{- end -}}
      {{- range $key := sortAlpha (uniq $keys) }}
      - {key: {{ $key | quote }}, path: {{ $key | quote }}}
      {{- end }}
{{- if $release.reviewKeySecret }}
- {name: portal-review-key, secret: {secretName: {{ $release.reviewKeySecret | quote }}, items: [{key: key, path: key}]}}
{{- end }}
{{- range $operation, $secret := dict "promotion" $release.promotionDSNSecret "rollback" $release.rollbackDSNSecret }}
{{- if $secret }}
- {name: routing-{{ $operation }}, secret: {secretName: {{ $secret | quote }}, items: [{key: dsn, path: dsn}]}}
{{- end }}
{{- end }}
{{- if $release.routingCAConfigMap }}
- {name: routing-ca, configMap: {name: {{ $release.routingCAConfigMap | quote }}, items: [{key: ca.crt, path: ca.crt}]}}
{{- end }}
{{- end -}}
