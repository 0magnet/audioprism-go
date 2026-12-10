#!/usr/bin/env bash
# bench-frontends.sh compares the frontends on the same scenes: each run of
# each contender in a session of its own, its CPU time sampled over the middle
# of the run and its memory (PSS) summed over every process of the session.
#
#   scripts/bench-frontends.sh [-r RUNS] [-s SECONDS] [-o OUT.jsonl] [SCENE...]
#
# SCENE is spectrogram, knobs or both (the default). Runs are interleaved:
# every contender of every scene runs once before any runs twice. Run it from
# the repository root on a desktop session (DISPLAY), since w --dev compiles
# the Gio page from this checkout. Windows open on the display.
#
# Each run is one JSON line in OUT: the page's or window's framestats report
# plus label, run, cpu_pct, pss_mb and load (the 1-minute load average when
# the run started). A table of medians follows on stdout.
#
# Environment: AUDIOPRISM, a built binary (default: built here into the work
# directory); BRAVE, the browser (default Brave nightly); PORT for w (8097).
set -euo pipefail
set -f

runs=3
secs=40
out=""
while getopts "r:s:o:" opt; do
	case $opt in
	r) runs=$OPTARG ;;
	s) secs=$OPTARG ;;
	o) out=$OPTARG ;;
	*) sed -n '2,20p' "$0"; exit 2 ;;
	esac
done
shift $((OPTIND - 1))
scenes=("$@")
[ ${#scenes[@]} -gt 0 ] || scenes=(spectrogram knobs)
[ "$secs" -ge 20 ] || { echo "need at least 20 seconds a run" >&2; exit 2; }

work=$(mktemp -d "${TMPDIR:-/tmp}/bench-frontends.XXXXXX")
[ -n "$out" ] || out=$work/results.jsonl
port=${PORT:-8097}
brave=${BRAVE:-/opt/brave.com/brave-nightly/brave}
export DISPLAY=${DISPLAY:-:0}
bin=${AUDIOPRISM:-}
if [ -z "$bin" ]; then
	bin=$work/audioprism
	go build -o "$bin" .
fi

server=""
cleanup() {
	[ -n "$server" ] && kill -- -"$server" 2>/dev/null
	true
}
trap cleanup EXIT

reports=$work/reports.jsonl
: >"$reports"
setsid "$bin" w --dev --bind 127.0.0.1 -p "$port" --bench-out "$reports" >"$work/w.log" 2>&1 &
server=$!
base=http://127.0.0.1:$port
for _ in $(seq 1 60); do
	curl -fs -o /dev/null "$base/knobs" && break
	sleep 1
done
# Compile the Gio page now, so no run waits for it.
curl -fs -o /dev/null "$base/gio.wasm"

hz=$(getconf CLK_TCK)

# session_ticks is the CPU time of every process in session $1, in ticks.
session_ticks() {
	local t=0 p
	for p in $(ps -o pid= -s "$1"); do
		[ -r "/proc/$p/stat" ] && t=$((t + $(awk '{print $14+$15}' "/proc/$p/stat" 2>/dev/null || echo 0)))
	done
	echo "$t"
}

# session_pss is the proportional set size of session $1, in KiB.
session_pss() {
	local k=0 p v
	for p in $(ps -o pid= -s "$1"); do
		v=$(awk '/^Pss:/{print $2}' "/proc/$p/smaps_rollup" 2>/dev/null)
		k=$((k + ${v:-0}))
	done
	echo "$k"
}

# contenders lists a scene's contenders, one "label kind target" a line: kind
# native runs the binary with target's arguments, kind page opens target.
contenders() {
	case $1 in
	spectrogram)
		echo "gio-native native g --bench $secs"
		echo "wasm-webgl page /?bench=$secs"
		echo "gio-wasm page /gio?bench=$secs"
		;;
	knobs)
		echo "gio-native native g --scene knobs --bench $secs"
		echo "dom-wasm page /knobs?bench=$secs"
		echo "gio-wasm page /gio?scene=knobs&bench=$secs"
		echo "webgl-atlas page /knobs-webgl?bench=$secs"
		echo "dom-sprites page /knobs-sprites?bench=$secs"
		;;
	*) echo "unknown scene $1" >&2; exit 2 ;;
	esac
}

# run_one runs one contender once and appends its line to $out.
run_one() {
	local scene=$1 run=$2 label=$3 kind=$4
	shift 4
	local load before sid c0 c1 kib rep="" size=680,580
	[ "$scene" = knobs ] && size=1290,780
	load=$(cut -d' ' -f1 /proc/loadavg)
	before=$(wc -l <"$reports")
	if [ "$kind" = native ]; then
		setsid "$bin" "$@" >"$work/native.out" 2>/dev/null &
	else
		rm -rf "$work/profile"
		setsid "$brave" --user-data-dir="$work/profile" --remote-debugging-port=9334 \
			--no-first-run --no-default-browser-check --mute-audio \
			--window-size=$size --app="$base$1" >/dev/null 2>&1 &
	fi
	sid=$!
	sleep 5
	c0=$(session_ticks "$sid")
	sleep $((secs - 10))
	c1=$(session_ticks "$sid")
	kib=$(session_pss "$sid")
	for _ in $(seq 1 60); do
		if [ "$kind" = native ]; then
			rep=$(head -1 "$work/native.out" 2>/dev/null || true)
		else
			rep=$(tail -n +$((before + 1)) "$reports" | head -1)
		fi
		[ -n "$rep" ] && break
		sleep 1
	done
	kill -- -"$sid" 2>/dev/null || true
	sleep 2
	kill -9 -- -"$sid" 2>/dev/null || true
	[ -n "$rep" ] || rep='{}'
	jq -c --arg l "$label" --arg s "$scene" --argjson r "$run" --argjson l1 "$load" \
		--argjson c "$(awk -v d=$((c1 - c0)) -v hz="$hz" -v s=$((secs - 10)) 'BEGIN{printf "%.1f", 100*d/hz/s}')" \
		--argjson m "$((kib / 1024))" \
		'. + {label: $l, scene: $s, run: $r, cpu_pct: $c, pss_mb: $m, load: $l1}' <<<"$rep" | tee -a "$out"
}

for run in $(seq 1 "$runs"); do
	for scene in "${scenes[@]}"; do
		while read -r label kind target; do
			# shellcheck disable=SC2086 # target is the contender's arguments
			run_one "$scene" "$run" "$label" "$kind" $target
		done < <(contenders "$scene")
	done
done

echo
echo "medians of $runs runs of $secs s ($out)"
jq -rs '
	def median: sort | if length == 0 then null else .[length / 2 | floor] end;
	def r1: if . == null then "-" else (. * 10 | round / 10 | tostring) end;
	["scene", "label", "fps", "median_ms", "p99_ms", "max_ms", "late", "cpu_pct", "pss_mb", "load"],
	(group_by(.scene, .label)[] | . as $g | [$g[0].scene, $g[0].label] +
		([ "fps", "median_ms", "p99_ms", "max_ms", "late", "cpu_pct", "pss_mb", "load" ]
		| map(. as $k | [$g[][$k] | select(. != null)] | median | r1)))
	| @tsv' "$out" | column -t
