# Feature: document/firmagob — FirmaGob (FEA del Estado de Chile) signing adapter

Locator: `odd/tasks/firmagob-signer.md` (tracked) · Engram topic `odd/firmagob-signer/tasks`
Branch `feat/firmagob-signer` (worktree `~/Workspace/vogel-worktrees/firmagob`, from origin/master ee7c94e). Delivery: ask-on-risk. Runner: `go test ./... -race`, `golangci-lint run --build-tags=integration`.
First consumer: partida (budget certificates signed by the unit head with his FEA and OTP).

## Specs
- S1 Scope. New package `document/firmagob`, an adapter for the FirmaGob API v2 (manual "Integración API Firma v2", 2026-02-25; text at /tmp/claude-1000/s/451521876842/scratchpad/fg/m.txt). PDF only ("Firma atendida" with OTP and "Firma desatendida" without it). XML, JSON and hash signing are out of scope. Stability: experimental. No new module dependency (JWT HS256 with go-jose/v4, already in go.mod).
- S2 Port compatibility. `document.Signer` (`Sign(ctx, pdf []byte) ([]byte, error)`) does not change. The per-call data the port lacks (run, purpose, OTP, layout) goes through the adapter: `(*Client).SignPDF(ctx, pdf, Request)` plus `(*Client).Signer(Request) document.Signer`, which binds one request's data and satisfies the port. The `document` package comment that says signing is out of scope is updated to point to the adapter.
- S3 Request, as the manual states: `POST <base>/firma/v2/files/tickets`; production `https://api.firma.digital.gob.cl`, test `https://api.firma.cert.digital.gob.cl`. Body: `token`, `api_token_key`, `files` (one item: `content-type` "application/pdf", `content` base64, `description`, `checksum` SHA256, optional `layout`). Header `OTP` only for firma atendida: "en caso de ser firma desatendida, no se debe enviar esta cabecera".
- S4 Token: JWT "encriptado en algoritmo HS256 y firmado con clave simétrica" with claims `run` ("no debe contener puntos, guión ni tampoco el dígito verificador"), `entity` ("Mismo nombre que aparece en la RA"), `purpose` ("Mismo nombre de propósito que aparece en la RA"), `expiration` ("fecha expiración del token en hora chilena formato ISODate (YYYY-MM-DDTHH:MM:SS). No puede ser mayor a 30 minutos del momento actual."). Chilean time is America/Santiago, available without system tzdata.
- S5 Limits: "El tamaño de la solicitud no puede exceder el tamaño máximo que son 5 MB." The adapter refuses a larger request before sending. Bounded timeout and response size, as `document/gotenberg` does.
- S6 Response: the signed PDF is `files[0].content` (base64) when `status` is "OK"; `checksum_original` must match the sent checksum; `metadata` may report the OTP expired. Field names differ between the manual's schema and its examples (`OTP_expired` vs `otpExpired`); accept both.
- S7 Errors, typed so the consumer can tell the user what happened: 400 and 404 (rejected request, a retry does not help); 412 or body status 401 ("Verificaciòn de OTP fallido", "El OTP ingresado no es válido"); 429 ("Ha excedido el número máximo de intentos de OTP. Intente mas tarde"); 500/502/503/504 transient. FirmaGob's `error` text is kept (bounded); the secret, the token and the OTP never appear in errors.
- S8 Secrets: the app secret and the OTP never leave the request (no logging, no error text, no String/GoString leak of Config).
- S9 Docs: CHANGELOG `[Unreleased]` entry (Spanish, existing style), `docs/STABILITY.md` experimental list, package doc. FirmaGob does not store documents and gives no verification code: the consumer keeps the signed PDF (for example through `document`), and the doc says so.

## Tasks
| ID | Specs | Route | Status | Commit |
|---|---|---|---|---|
| T1 | S1-S9 | delegated (context backstop: parent session long) | done | 31735d9, 69e5e46, fix below |

## Log
- L1 (2026-12-18, partida session): "consideraremos agregar FEA de gobierno, la tenemos solo debes crear la integración, quizas debamos incluirla en vogel... /home/oscarescobar/Downloads/20260225-IntegracionApiFirmav2.pdf"; later "primero esperemos que se haga otra cosa que se esta haciendo en este momento y empezamos con vogel"; today "ok, ahora tenemos lugar para hacer la firma en vogel...".
- L2: Design: non-breaking (keep `document.Signer`, add SignPDF + a binding Signer), as recommended in the partida session. Risk: item 2 (credentials: app secret, OTP) → independent verifier after checks.
- L3 (2026-12-18): Writer done (tests first: 15 behavior-level RED against a stub, then GREEN). Choices: Secret >= 32 bytes (go-jose HS256 minimum); Description required; OTP `^[0-9A-Za-z]{1,32}$`; ErrInvalidResponse is neither rejected nor transient (a 200 may mean signed and OTP spent); tzdata embedded.
- L4 (2026-12-18): Independent verifier: S1-S6, S9 PASS; S7/S8 PARTIAL with two blockers. B1: the client followed redirects and net/http forwards the custom OTP header and replays the body to the new host. B2: api_token_key was not scrubbed from error text. Fixed by the parent in one batch, RED observed first: the adapter uses a copy of the HTTP client with CheckRedirect = ErrUseLastResponse (3xx -> ErrUnexpectedStatus); the scrubber also removes api_token_key and the JWT payload and signature segments. Recheck: the two new tests pass, package tests and module suite pass, lint 0 issues (both tag sets).
