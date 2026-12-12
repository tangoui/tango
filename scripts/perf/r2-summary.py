#!/usr/bin/env python3
"""Summarize survey logs using per-round quantiles and medians across rounds."""
import argparse
from collections import defaultdict
import math
from pathlib import Path
import re
from statistics import median


def p95(values):
    return sorted(values)[math.ceil(0.95 * len(values)) - 1]


def ms(ns):
    return f"{ns / 1_000_000:.3f}"


def table(head, rows):
    print("| " + " | ".join(head) + " |")
    print("| " + " | ".join("---" for _ in head) + " |")
    for row in rows:
        print("| " + " | ".join(str(cell) for cell in row) + " |")
    print()


def summarize_components(path, supplemental):
    budget, steady, interaction = defaultdict(list), defaultdict(list), defaultdict(list)
    failures = 0
    lines = path.read_text().splitlines()
    for supplement in supplemental:
        lines.extend(line for line in supplement.read_text().splitlines() if line.startswith(("STEADY ", "INTERACTION ")))
    for line in lines:
        if line.startswith("PERF "):
            _, scene, elapsed, limit, status, *_ = line.split()
            if int(limit) > 0:
                budget[scene].append((int(elapsed), int(limit), status == "over"))
        elif line.startswith(("STEADY ", "INTERACTION ")):
            marker, scene, _, mid, high = line.split()
            exact = steady if marker == "STEADY" else interaction
            exact[scene].append((int(mid), int(high)))
        elif line.startswith("--- FAIL: TestPerfSurveyBudgets"):
            failures += 1
    if not budget:
        return
    print(f"### {path.stem}\n")
    print(f"预算场景 {len(budget)} 项，完整运行失败 {failures} 轮。耗时单位为 ms。\n")
    for suffix in ("steady", "Interact", "Mount", "100k"):
        if suffix == "steady":
            top = sorted(steady, key=lambda k: median(x[0] for x in steady[k]), reverse=True)[:15]
            table(("稳态场景", "轮数", "帧 P50", "帧 P95", "预算倍数"),
                  ((k, len(steady[k]), *(ms(median(col)) for col in zip(*steady[k])), "未设") for k in top))
            continue
        entries = {k: v for k, v in budget.items() if k.endswith(suffix)}
        top = sorted(entries, key=lambda k: median(x[0] for x in entries[k]), reverse=True)[:15]
        rows = []
        for key in top:
            samples = entries[key]
            elapsed = [x[0] for x in samples]
            frame = interaction[key.split("/")[0]] if suffix == "Interact" else []
            rows.append((key, len(samples), ms(median(elapsed)), ms(p95(elapsed)),
                         f"{ms(median(x[1] for x in frame))}" if frame else "—",
                         f"{median(ns / cap for ns, cap, _ in samples):.2f}×",
                         f"{sum(o for _, _, o in samples)}/{len(samples)}"))
        table(("预算场景", "轮数", "轮级 P50", "轮级 P95", "帧 P95", "预算倍数", "超预算"), rows)


def summarize_run(path):
    frames = defaultdict(lambda: defaultdict(list))
    texts = defaultdict(list)
    memory = defaultdict(list)
    starts = defaultdict(list)
    spans = defaultdict(list)
    arm = None
    case = "gallery"
    renderer = "unknown"
    footprint_stage = None
    for line in path.read_text().splitlines():
        if line.startswith("FRAME "):
            _, scene, pair, renderer, _, *data = line.split()
            frames[scene, renderer][pair].append(tuple(map(int, data)))
        elif line.startswith("TEXT "):
            _, corpus, _, engine, system, wrap, _, mid, high = line.split()
            texts[corpus, engine, system, wrap].append((int(mid[4:]), int(high[4:])))
        elif line.startswith("NATIVE pair="):
            arm = re.search(r"arm=(\S+)", line)[1]
            parent = int(line.split("=")[-1])
        elif line.startswith("NATIVE_PRESENT ") and arm:
            starts["gallery", arm].append(int(line.split("=")[-1]) - parent)
        elif line.startswith("MEMORY_BEFORE "):
            renderer = re.search(r"renderer=(\S+)", line)[1]
        elif line.startswith("MEMORY "):
            _, stage, metric, value = line.split()
            memory[arm, renderer, stage, metric].append(int(value))
        elif line.startswith("FOOTPRINT "):
            footprint_stage = line.split()[1]
        elif footprint_stage and (match := re.search(r"Footprint:\s+(\d+) B", line)):
            memory[arm, renderer, footprint_stage, "footprint_bytes"].append(int(match[1]))
            footprint_stage = None
        elif line.startswith("STARTUP case="):
            case, arm = re.search(r"case=(\S+) arm=(\S+)", line).groups()
        elif line.startswith("STARTUP_TOTAL "):
            case, mode, value = re.search(r"case=(\S+) arm=(\S+).* ns=(\d+)", line).groups()
            starts[case, mode].append(int(value))
        elif "tango-startup stage=" in line and arm:
            match = re.search(r"stage=(\S+) elapsed_ns=(\d+)", line)
            if match:
                spans[case, arm, match[1]].append(int(match[2]))

    print(f"### {path.stem}\n")
    if frames:
        rows = []
        for (scene, backend), pairs in sorted(frames.items()):
            def summarize(sample, pos, op=median):
                available = [x[pos] for x in sample if x[pos] >= 0]
                return op(available) if available else math.nan

            def across(pos, op=median):
                values = [summarize(p, pos, op) for p in pairs.values()]
                values = [x for x in values if not math.isnan(x)]
                return median(values) if values else math.nan

            def timecell(position, op=median):
                value = across(position, op)
                return ms(value) if not math.isnan(value) else "—"

            def countcell(position):
                value = across(position)
                return f"{value:g}" if not math.isnan(value) else "—"

            rows.append((scene, backend, len(pairs), timecell(0), timecell(0, p95),
                         *(timecell(pos) for pos in range(1, 6)), *(countcell(pos) for pos in range(6, 10))))
        table(("场景", "路径", "轮数", "总 P50 ms", "总 P95 ms", "页面回调 P50",
               "渲染前 P50", "Render P50", "Execute P50", "GPU P50",
               "命令", "批次", "预计绘制", "纹理字节"), rows)
    if starts:
        table(("场景", "启动臂", "进程数", "首帧 P50 ms", "首帧 P95 ms"),
              ((case, mode, len(ns), ms(median(ns)), ms(p95(ns))) for (case, mode), ns in sorted(starts.items())))
    if spans:
        table(("场景", "启动臂", "阶段", "进程数", "P50 ms", "P95 ms"),
              ((*key, len(ns), ms(median(ns)), ms(p95(ns))) for key, ns in sorted(spans.items())))
    if memory:
        table(("启动臂", "路径", "阶段", "指标", "进程数", "P50 MiB", "P95 MiB"),
              ((*key, len(vals),
                f"{median(vals) / (1024 if key[3] == 'rss_kib' else 1048576):.2f}",
                f"{p95(vals) / (1024 if key[3] == 'rss_kib' else 1048576):.2f}")
               for key, vals in sorted(memory.items())))
    if texts:
        table(("文档", "字体引擎", "请求", "换行", "轮数", "P50 ms", "P95 ms"),
              ((*key, len(vals), *(ms(median(col)) for col in zip(*vals))) for key, vals in sorted(texts.items())))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--supplement", action="append", default=[], type=Path)
    parser.add_argument("logs", nargs="+", type=Path)
    args = parser.parse_args()
    for path in args.logs:
        if "components" in path.stem:
            summarize_components(path, args.supplement)
        else:
            summarize_run(path)


if __name__ == "__main__":
    main()
