# Copyright 2024 The west2-online Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#    http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

set -e

PREFIX="${PREFIX:-[Makefile]}"

get_session() {
    if [ -n "$TMUX" ]; then
        tmux display-message -p '#{session_name}'
    else
        echo fzuhelp
    fi
}

find_win() {
    local session="$1" name="$2" exclude="${3:-}"
    tmux list-windows -t "$session" -F '#{window_index} #{window_name}' 2>/dev/null \
        | awk -v n="$name" -v o="$exclude" '$2==n && $1!=o {print $1; exit}' || true
}

kill_session() {
    command -v tmux >/dev/null 2>&1 || { echo "$PREFIX tmux is not installed."; exit 1; }
    local session
    session=$(get_session)
    if tmux kill-session -t "$session" 2>/dev/null; then
        echo "$PREFIX Killed tmux session '$session'."
    else
        echo "$PREFIX Tmux session '$session' is not running."
    fi
}

start_service() {
    local service="$1" attach="${2:-}"
    command -v tmux >/dev/null 2>&1 || {
        echo "$PREFIX tmux is not installed. Please install tmux (or psmux on Windows) first."
        exit 1
    }

    local workdir bash_bin session cur_win win_name old_idx
    workdir=$(pwd -W 2>/dev/null || pwd)
    bash_bin=$(cygpath -w "$(git --exec-path 2>/dev/null)/../../../bin/bash.exe" 2>/dev/null \
        || cygpath -w "$(command -v bash)" 2>/dev/null \
        || echo bash)
    session=$(get_session)
    cur_win=$([ -n "$TMUX" ] && tmux display-message -p -t "${TMUX_PANE:-}" '#{window_index}' 2>/dev/null || true)
    win_name="fzuhelper-$service"
    old_idx=$(find_win "$session" "$win_name")

    local cmd=("$bash_bin" ./docker/script/entrypoint.sh "$service")

    if [ -n "$old_idx" ] && [ "$old_idx" = "$cur_win" ]; then
        local left_pane
        left_pane=$(tmux list-panes -t "$session:$old_idx" -F '#{pane_id}' | sed -n '1p')
        if [ "$left_pane" != "${TMUX_PANE:-}" ]; then
            tmux respawn-pane -k -t "$left_pane" -c "$workdir" -- "${cmd[@]}"
        fi
    else
        if tmux has-session -t "$session" 2>/dev/null; then
            local win_target="$session:"
            tmux -V 2>/dev/null | grep -qi psmux && win_target="$session" || true
            tmux new-window -t "$win_target" -n "$win_name" -c "$workdir" -- "${cmd[@]}"
        else
            tmux new-session -d -s "$session" -n "$win_name" -- "${cmd[@]}"
        fi

        local win
        win="$session:$(find_win "$session" "$win_name" "$old_idx")"
        tmux select-window -t "$win"
        tmux split-window -h -t "$win" -c "$workdir"
        tmux select-layout -t "$win" even-horizontal
        [ -n "$old_idx" ] && tmux kill-window -t "$session:$old_idx" 2>/dev/null || true
    fi

    if [ -z "$TMUX" ] && [ "$attach" = "--attach" ]; then
        exec tmux attach-session -t "$session"
    fi
}

case "${1:-}" in
    kill)
        kill_session
        ;;
    start)
        [ -n "${2:-}" ] || { echo "$PREFIX Service name is required."; exit 1; }
        start_service "$2" "${3:-}"
        ;;
    *)
        echo "Usage: $0 <start <service> [--attach] | kill>" >&2
        exit 1
        ;;
esac
