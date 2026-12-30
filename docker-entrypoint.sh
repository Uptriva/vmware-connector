#!/bin/sh
set -e

if [ "$1" = "-config" ] || [ "${1#-}" != "$1" ]; then
  exec /dist/vmware-connector "$@"
fi

exec "$@"
