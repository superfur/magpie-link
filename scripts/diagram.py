"""Generate the workflow diagram (docs/images/workflow*.svg) in English and Chinese.

Run `python3 scripts/diagram.py`. To refresh the PNG copies, render each SVG at
1280x800 with any browser, for example:
  chrome --headless --screenshot=docs/images/workflow.png --window-size=1280,800 \
         --force-device-scale-factor=2 docs/images/workflow.svg
"""
from html import escape
from pathlib import Path

OUT = Path(__file__).resolve().parents[1] / "docs" / "images"
W, H = 1280, 800
SANS = "'Avenir Next','Segoe UI','PingFang SC','Hiragino Sans GB','Microsoft YaHei','Noto Sans CJK SC',sans-serif"
MONO = "ui-monospace,'SF Mono',Menlo,Consolas,'PingFang SC',monospace"
PAGE, CARD, SUNK, LINE = "#f3f1ec", "#fffefb", "#ebe8e1", "#d9d5cb"
INK, INK2, INK3, BLUE, GREEN = "#15181c", "#5d6168", "#8b8e94", "#257de0", "#0a8f1f"

TEXT = {
    "en": {
        "title": "Magpie Link", "subtitle": "One SSH tunnel from your computer to your own Magpie gateway",
        "how": "HOW A REQUEST TRAVELS", "steps_title": "FROM ZERO TO WORKING",
        "zones": ["YOUR COMPUTER", "YOUR SERVER", "INTERNET"],
        "nodes": [
            ("Your apps", ["Claude Code and any", "Anthropic / OpenAI", "compatible client"]),
            ("magpie-link", ["forward  127.0.0.1:13425", "panel    127.0.0.1:13426", "keychain-stored password"]),
            ("SSH entry", ["password login", "pinned ED25519", "host fingerprint"]),
            ("Magpie gateway", ["listens only on", "127.0.0.1:3425", "models · quota · usage"]),
            ("Model provider", ["your subscription", "or API account"]),
        ],
        "links": ["HTTP on loopback", "encrypted SSH tunnel", "direct-tcpip", "HTTPS"],
        "steps": [
            ("Prepare the server", "GET /v1/models → 200", ["Magpie is running; note the", "SSH host fingerprint."]),
            ("Create the config", "magpie-link init", ["Fill in address, user,", "fingerprint and models."]),
            ("Store credentials", "magpie-link setup", ["The password goes into", "the system keychain."]),
            ("Start the tunnel", "magpie-link run", ["Or install.sh / install.cmd", "to start at every login."]),
            ("Watch and control", "magpie-link ui", ["Remaining quota, latency,", "one-click reconnect."]),
            ("Get to work", "magpie-link claude", ["Claude Code now talks", "to your own gateway."]),
        ],
        "recover_title": "IF THE LINK DROPS",
        "recover": ["keepalive probe every 15 s", "auto-reconnect, 1 s → 30 s backoff", "new requests wait up to 10 s",
                    "wrong password or fingerprint: paused until you fix it and press Reconnect"],
    },
    "zh-CN": {
        "title": "Magpie Link", "subtitle": "用一条 SSH 隧道，把本机连到你自己的 Magpie 网关",
        "how": "一次请求经过的路径", "steps_title": "从零到可用",
        "zones": ["你的电脑", "你的服务器", "互联网"],
        "nodes": [
            ("你的应用", ["Claude Code，以及任何", "兼容 Anthropic / OpenAI", "接口的客户端"]),
            ("magpie-link", ["转发  127.0.0.1:13425", "面板  127.0.0.1:13426", "密码保存在系统密码库"]),
            ("SSH 入口", ["密码登录", "固定校验 ED25519", "主机指纹"]),
            ("Magpie 网关", ["只监听", "127.0.0.1:3425", "模型 · 额度 · 用量"]),
            ("模型服务商", ["你的订阅", "或 API 账号"]),
        ],
        "links": ["本机回环 HTTP", "加密的 SSH 隧道", "direct-tcpip", "HTTPS"],
        "steps": [
            ("准备服务器", "GET /v1/models → 200", ["确认 Magpie 在运行，", "记下 SSH 主机指纹。"]),
            ("创建配置", "magpie-link init", ["填写地址、账号、", "指纹和模型。"]),
            ("保存凭据", "magpie-link setup", ["密码存入", "系统密码库。"]),
            ("启动隧道", "magpie-link run", ["或用 install.sh / install.cmd", "设为登录后自启动。"]),
            ("查看与控制", "magpie-link ui", ["剩余额度、延迟，", "一键重连。"]),
            ("开始工作", "magpie-link claude", ["Claude Code 走的就是", "你自己的网关。"]),
        ],
        "recover_title": "连接中断时",
        "recover": ["每 15 秒保活探测", "自动重连，1 秒 → 30 秒退避", "新请求最多等待 10 秒",
                    "密码或指纹不对：暂停，修正后点「重连」"],
    },
}


def text(x, y, s, size=13, fill=INK, weight=400, font=SANS, anchor="start", spacing=0):
    extra = f' letter-spacing="{spacing}"' if spacing else ""
    return (f'<text x="{x}" y="{y}" font-family="{font}" font-size="{size}" font-weight="{weight}" '
            f'fill="{fill}" text-anchor="{anchor}"{extra}>{escape(s)}</text>')


def build(t):
    o = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" role="img" aria-label="{escape(t["subtitle"])}">',
         '<defs><marker id="a" viewBox="0 0 10 10" refX="9" refY="5" markerUnits="userSpaceOnUse" markerWidth="11" markerHeight="11" orient="auto">'
         f'<path d="M0 0 10 5 0 10z" fill="{INK2}"/></marker>'
         '<marker id="g" viewBox="0 0 10 10" refX="9" refY="5" markerUnits="userSpaceOnUse" markerWidth="11" markerHeight="11" orient="auto">'
         f'<path d="M0 0 10 5 0 10z" fill="{GREEN}"/></marker></defs>',
         f'<rect width="{W}" height="{H}" fill="{PAGE}"/>',
         text(48, 62, t["title"], 30, INK, 700), text(48, 90, t["subtitle"], 15, INK2),
         text(48, 138, t["how"], 12, INK2, 600, spacing=1.2)]

    # 路径：五个节点，按所在位置分三组
    bw, bh, gap, x0, y0 = 196, 128, 51, 48, 190
    xs = [x0 + i * (bw + gap) for i in range(5)]
    for (a, b), label in zip(((0, 1), (2, 3), (4, 4)), t["zones"]):
        zx, zw = xs[a] - 14, xs[b] + bw - xs[a] + 28
        o.append(f'<rect x="{zx}" y="{y0 - 34}" width="{zw}" height="{bh + 52}" rx="16" fill="none" stroke="{LINE}" stroke-width="1.5" stroke-dasharray="5 5"/>')
        o.append(text(zx + 14, y0 - 14, label, 11, INK3, 600, spacing=1.2))
    for i, (name, lines) in enumerate(t["nodes"]):
        main = i == 1
        o.append(f'<rect x="{xs[i]}" y="{y0}" width="{bw}" height="{bh}" rx="12" fill="{INK if main else CARD}" stroke="{INK if main else LINE}" stroke-width="1.5"/>')
        o.append(text(xs[i] + 16, y0 + 32, name, 17, PAGE if main else INK, 700, MONO if main else SANS))
        for j, line in enumerate(lines):
            o.append(text(xs[i] + 16, y0 + 58 + j * 19, line, 12, "#c9ccd1" if main else INK2, 400, MONO if main else SANS))
    for i, label in enumerate(t["links"]):
        x1, x2, y, tunnel = xs[i] + bw + 4, xs[i + 1] - 5, y0 + bh / 2, i == 1
        o.append(f'<line x1="{x1}" y1="{y}" x2="{x2}" y2="{y}" stroke="{GREEN if tunnel else INK2}" stroke-width="{3 if tunnel else 1.5}" marker-end="url(#{"g" if tunnel else "a"})"/>')
        o.append(text((x1 + x2) / 2, y0 + bh + 36, label, 11, GREEN if tunnel else INK2, 600 if tunnel else 400, anchor="middle"))
        o.append(f'<line x1="{(x1 + x2) / 2}" y1="{y + 6}" x2="{(x1 + x2) / 2}" y2="{y0 + bh + 24}" stroke="{LINE}" stroke-width="1"/>')

    # 步骤：六张卡片
    o.append(text(48, 418, t["steps_title"], 12, INK2, 600, spacing=1.2))
    sw, sh, sg, sy = 184, 172, 16, 438
    for i, (name, cmd, lines) in enumerate(t["steps"]):
        x = 48 + i * (sw + sg)
        o.append(f'<rect x="{x}" y="{sy}" width="{sw}" height="{sh}" rx="12" fill="{CARD}" stroke="{LINE}" stroke-width="1.5"/>')
        o.append(f'<circle cx="{x + 28}" cy="{sy + 30}" r="14" fill="{BLUE}"/>')
        o.append(text(x + 28, sy + 35, str(i + 1), 14, "#ffffff", 700, MONO, "middle"))
        o.append(text(x + 16, sy + 72, name, 15, INK, 700))
        o.append(f'<rect x="{x + 12}" y="{sy + 86}" width="{sw - 24}" height="26" rx="6" fill="{SUNK}"/>')
        o.append(text(x + 20, sy + 103, cmd, 12, INK, 500, MONO))
        for j, line in enumerate(lines):
            o.append(text(x + 16, sy + 134 + j * 18, line, 12, INK2))
        if i < 5:
            o.append(f'<line x1="{x + sw + 2}" y1="{sy + 30}" x2="{x + sw + sg - 3}" y2="{sy + 30}" stroke="{INK2}" stroke-width="1.5" marker-end="url(#a)"/>')

    # 中断后的恢复
    ry = 646
    o.append(f'<rect x="48" y="{ry}" width="{W - 96}" height="106" rx="12" fill="{SUNK}"/>')
    o.append(text(68, ry + 30, t["recover_title"], 12, INK2, 600, spacing=1.2))
    cols = [68, 318, 608, 68]
    for i, line in enumerate(t["recover"]):
        x, y = cols[i], ry + (58 if i < 3 else 86)
        o.append(f'<circle cx="{x + 5}" cy="{y - 4}" r="4" fill="{GREEN if i < 3 else "#d28e05"}"/>')
        o.append(text(x + 18, y, line, 13, INK))
        if i < 2:
            o.append(text(cols[i + 1] - 26, y, "→", 14, INK3))
    o.append("</svg>")
    return "\n".join(o) + "\n"


def main():
    OUT.mkdir(parents=True, exist_ok=True)
    for lang, t in TEXT.items():
        name = "workflow.svg" if lang == "en" else f"workflow.{lang}.svg"
        (OUT / name).write_text(build(t), encoding="utf-8")
        print(OUT / name)


if __name__ == "__main__":
    main()
