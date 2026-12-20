#!/bin/sh
# Checks the fork against the upstream commit UPSTREAM names: every
# upstream file the fork changes says "Fork:" where it does, every file it
# adds is fork_* (or FORK.md, UPSTREAM, forkcheck/), and nothing upstream
# is deleted. Then runs the tests. Run from anywhere: sh forkcheck/check.sh
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
base=$(sed -n '1s/^\([0-9a-f]*\) .*/\1/p' UPSTREAM)
git cat-file -e "$base^{commit}" 2>/dev/null || {
	echo "upstream commit $base isn't here: git fetch upstream"
	exit 1
}
bad=0
changed=0
for f in $( (git diff --name-only --diff-filter=M "$base"; git diff --name-only --diff-filter=A "$base"; git ls-files --others --exclude-standard) | sort -u); do
	case "$f" in
	FORK.md | UPSTREAM | forkcheck/*) continue ;;
	esac
	changed=$((changed + 1))
	if git cat-file -e "$base:$f" 2>/dev/null; then
		grep -q 'Fork:' "$f" || { echo "$f: changed from upstream without a Fork: note"; bad=1; }
	else
		case "$(basename "$f")" in
		fork_*) ;;
		*) echo "$f: added by the fork but not named fork_*"; bad=1 ;;
		esac
	fi
done
for f in $(git diff --name-only --diff-filter=D "$base"); do
	echo "$f: deleted from upstream"
	bad=1
done
[ "$bad" = 0 ] || exit 1
GOWORK=off go vet ./... && GOWORK=off go test -count=1 ./... >/dev/null
echo "upstream $base plus $changed marked files; vet and tests pass"
