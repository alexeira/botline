#!/usr/bin/env bash
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
dir="$root/docs/agents/mistakes"
status=0

field() {
  sed -n '/^---$/,/^---$/p' "$1" | sed -n "s/^$2:[[:space:]]*//p" | head -1 | sed -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'$/\1/"
}

for f in "$dir"/*.md; do
  [ -e "$f" ] || continue
  [ "$(basename "$f")" = "_template.md" ] && continue
  name="${f#"$root"/}"
  for key in layer count dates agent rule; do
    if [ -z "$(field "$f" "$key")" ]; then
      echo "agent-check: $name is missing the field '$key'" >&2
      status=1
    fi
  done
  count="$(field "$f" count)"
  rule="$(field "$f" rule)"
  if [[ "$count" =~ ^[0-9]+$ ]] && [ "$count" -ge 2 ] && [ "$rule" = "pending" ]; then
    echo "agent-check: $name happened $count times and its rule is still pending; add a lint rule or write 'dismissed: <reason>'" >&2
    status=1
  fi
  case "$rule" in
    pending|dismissed:*) ;;
    *)
      if [ ! -e "$root/$rule" ]; then
        echo "agent-check: $name points to the rule '$rule', which does not exist" >&2
        status=1
      fi
      ;;
  esac
done

"$root/scripts/lint.sh" || status=1
unformatted="$(cd "$root" && gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "agent-check: gofmt would change these files:" >&2
  echo "$unformatted" >&2
  status=1
fi
go test ./... || status=1

exit "$status"
