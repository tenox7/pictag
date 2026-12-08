#!/bin/sh
# Runs pictag in the container. Without OLLAMA_HOST, it starts an Ollama
# server in the container and downloads the model to /models if it is not
# there. With OLLAMA_HOST, pictag uses that server.
set -e

# Find the model. Help and undo need no model. -host is like OLLAMA_HOST.
model=llava
needs_model=yes
host=$OLLAMA_HOST
[ $# -eq 0 ] && needs_model=no
prev=
for arg in "$@"; do
    case "$prev" in
    -model | --model) model=$arg ;;
    -host | --host) host=$arg ;;
    esac
    case "$arg" in
    -model=* | --model=*) model=${arg#*=} ;;
    -host=* | --host=*) host=${arg#*=} ;;
    -u | --u | -h | -help | --help) needs_model=no ;;
    esac
    prev=$arg
done

if [ "$needs_model" = yes ] && [ -z "$host" ]; then
    export OLLAMA_HOST=127.0.0.1:11434
    ollama serve >/tmp/ollama.log 2>&1 &
    tries=0
    until ollama list >/dev/null 2>&1; do
        tries=$((tries + 1))
        if [ "$tries" -gt 150 ]; then
            cat /tmp/ollama.log >&2
            echo "pictag: the Ollama server did not start" >&2
            exit 1
        fi
        sleep 0.2
    done
    if ! ollama show "$model" >/dev/null 2>&1; then
        if ! grep -qs " /models " /proc/mounts; then
            echo "pictag: no volume on /models, so the model is lost when the container stops" >&2
        fi
        ollama pull "$model"
    fi
fi

exec pictag "$@"
