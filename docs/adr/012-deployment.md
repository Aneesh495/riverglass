# Loopback deployment

Browser play needs an HTTP server, and private rooms need careful identity scoping.

Listen on loopback by default, apply one bearer credential per seat, and leave any external ingress and TLS configuration to deployment.

Public exposure by default would change who can send work to the service. Loopback supports a self-contained local install. Remote rooms require a reachable, secured address and an out-of-band invite.

[Implementation and context](../../cmd/riverglass/serve.go)
