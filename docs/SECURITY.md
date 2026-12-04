# Quinoa Hub Package Signing

Generate an Ed25519 keypair:

    ./qhub-sign keygen private.key public.key

Sign a repository index or other release file:

    ./qhub-sign sign private.key repository/index.json

Verify it:

    ./qhub-sign verify public.key repository/index.json repository/index.json.sig

Keep private.key private. Never upload it to a public repository.

Signatures are detached. Verification must be performed against a trusted
public key. Signing alone does not automatically make the package manager
reject unsigned repository data.
