# @sneat/extension-contactus-ui

Reusable Contactus presentation components and pipes for other extensions.
This package may depend on `@sneat/extension-contactus-contract`, but never on
the Contactus runtime. Concrete services are supplied by the host application
through the contract's injection tokens.

This is a public package: consumers install it from npm, and releases are made
by the repository's GitHub workflow when changes land on `main`.

This package exists because Contactus UI is reused by Calendarius, Sizeus, and
other extensions. Extensions without real cross-extension UI reuse should keep
their UI inside their runtime package.
