# Fresh-clone check

Use the actual repository URL and tag assigned for assessment. Do not copy the working directory as a substitute for cloning.

1. Clone the repository into a new directory.
2. Check out the capstone tag if the course requires one.
3. Enter `Capstone_Project` (or the repository root if the project has been moved there).
4. Confirm Go 1.23 or newer is installed.
5. Set `JWT_SECRET` to a random value of at least 32 characters.
6. Run `go test ./...`, `go test -race ./...`, `go vet ./...`, and `make verify`.
7. Start the API and run `make api-test` from a second terminal.
8. Run `make shutdown` and confirm the process exits cleanly.
9. Record the date, Go version, commit hash and actual command output below.

## Result record

- Repository URL: ______________________________
- Commit/tag checked: __________________________
- Date and Go version: _________________________
- Commands completed: __________________________
- Failures or notes: ____________________________

Do not mark this checklist complete until the commands have been run from the fresh clone.
