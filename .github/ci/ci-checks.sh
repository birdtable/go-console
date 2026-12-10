# Task ci-checks's shell: every check runs, and any red one fails the task.
set -eo pipefail
failed=
go tool -modfile=tools/task.mod task fmt || failed="$failed fmt"
go tool -modfile=tools/task.mod task size || failed="$failed size"
go tool -modfile=tools/task.mod task secrets || failed="$failed secrets"
go tool gate marks || failed="$failed marks"
go tool gate contract || failed="$failed contract"
go tool -modfile=tools/task.mod task apigate || failed="$failed apigate"
go tool -modfile=tools/task.mod task vet-systems || failed="$failed vet-systems"
if [ -n "$failed" ]; then echo "failed:$failed" | tee -a "$GITHUB_STEP_SUMMARY"; exit 1; fi
