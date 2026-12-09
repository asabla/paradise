FROM busybox:1.37.0-musl@sha256:f6a95d611e0a8780fabdb2aec43e31275b2720dfefa3e41b16835bfc42454478 AS completed
USER 10001:10001
CMD ["sh","-ec","test ! -e /var/run/secrets/kubernetes.io/serviceaccount/token && echo fixture-complete"]

FROM completed AS waiting
CMD ["sleep","300"]

FROM completed AS session
COPY --chmod=0555 session.sh /bin/session-fixture
CMD ["/bin/session-fixture"]
