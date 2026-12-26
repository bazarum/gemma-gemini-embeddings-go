#!/bin/sh
# Close a maestro review: validate the task file, then delete its three
# review findings siblings. Re-runnable once the siblings are already gone.
set -eu

if [ $# -ne 1 ]; then
  echo "usage: sh scripts/cerrar-review-maestro.sh <task-file.md>" >&2
  exit 2
fi

task_file=$1
if [ ! -f "$task_file" ]; then
  echo "cerrar-review-maestro: task file not found: $task_file" >&2
  exit 1
fi

if ! ralph-loop inspect format-errors "$task_file"; then
  echo "cerrar-review-maestro: format-errors failed; keeping review reports" >&2
  exit 1
fi

dir=$(dirname "$task_file")
base=$(basename "$task_file" .md)

for sibling in \
  "$dir/$base-review-logs.md" \
  "$dir/$base-review-plan.md" \
  "$dir/$base-review-inventario.md"; do
  if [ -f "$sibling" ]; then
    rm "$sibling"
    echo "cerrar-review-maestro: removed $sibling"
  else
    echo "cerrar-review-maestro: absent $sibling"
  fi
done

echo "cerrar-review-maestro: done ($task_file valid)"