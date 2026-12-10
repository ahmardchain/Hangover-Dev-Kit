#!/usr/bin/env bash
# cut-demo.sh: build the ~25 s README GIF from the full recording.
# docs/img/demo.mp4 is the uncut vhs recording (78 s, docs/demo.tape). The GIF
# keeps doctor, the failing gnokey deploy, explain, the sized deploy, the live
# line and the decoded call, and replaces the 45 s approver wait
# (09:02:18Z sent -> 09:03:03Z live) with docs/img/demo-card.png.
# Cut points are seconds in demo.mp4; re-check them if you re-record.
set -euo pipefail
cd "$(dirname "$0")/.."
seg() { echo "[0:v]trim=$1:$2,setpts=PTS-STARTPTS,fps=12[$3];"; }
F="$(seg 1.8 5.3 a)$(seg 11.0 13.6 b)$(seg 15.7 19.15 c)$(seg 22.8 26.8 d)"
F+="[1:v]fps=12,trim=0:2.5,setpts=PTS-STARTPTS,format=yuv420p[e];$(seg 69.9 71.9 f)"
F+="[0:v]trim=74.3:78.2,setpts=PTS-STARTPTS,fps=12,tpad=stop_mode=clone:stop_duration=3[g];"
F+="[a][b][c][d][e][f][g]concat=n=7:v=1:a=0,split[x][y];[x]palettegen=max_colors=96:stats_mode=diff[p];"
F+="[y][p]paletteuse=dither=none:diff_mode=rectangle[v]"
ffmpeg -y -loglevel error -i docs/img/demo.mp4 -loop 1 -i docs/img/demo-card.png -filter_complex "$F" -map "[v]" docs/img/demo.gif
ffprobe -v error -show_entries format=duration -of csv=p=0 docs/img/demo.gif
