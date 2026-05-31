# HACK BATTLE - 黑客攻防文字流对战游戏

一款供程序员在办公室局域网联机玩的纯文本黑客攻防文字流对战小游戏。

## 项目结构

```
bc5/
├── server/              # Go 语言服务器
│   ├── main.go         # 入口文件
│   ├── game.go         # 游戏核心逻辑
│   ├── room.go         # 房间和 WebSocket 管理
│   ├── go.mod
│   └── hackbattle-server  # 编译后的可执行文件
└── client/              # Python 命令行客户端
    └── client.py       # 客户端代码
```

## 游戏特性

- ⚡ **20 tick/s 虚拟网络沙盒** - 每秒 20 次状态更新
- 🌊 **代码瀑布流** - 满屏乱飞的黑客风格代码流
- 🎮 **实时对战** - 两名玩家在同一房间对战
- 🔥 **多种攻击方式** - 端口扫描、DDoS、SQL注入、木马、勒索软件
- 🛡️ **防御系统** - 防火墙升级、杀毒软件、系统修复
- 🎨 **彩色终端渲染** - 炫酷的 ANSI 彩色文字和血条

## 快速开始

### 1. 启动服务器

```bash
cd server
./hackbattle-server
```

或者重新编译：

```bash
cd server
go build -o hackbattle-server .
./hackbattle-server
```

服务器将在 `localhost:8080` 启动。

### 2. 启动客户端（两个终端窗口）

**终端 1（玩家 1）：**
```bash
cd client
python3 client.py
```

**终端 2（玩家 2）：**
```bash
cd client
python3 client.py
```

连接到局域网服务器：
```bash
python3 client.py 192.168.x.x 8080
```

## 游戏指令

| 指令 | 费用 | 描述 |
|------|------|------|
| `scan` | 10 | 扫描对方网络 |
| `portscan` | 25 | 端口扫描攻击（快速，低伤害） |
| `ddos` | 50 | DDoS 攻击（慢速，高伤害） |
| `sql` | 40 | SQL 注入（高防火墙穿透） |
| `malware` | 60 | 投放木马病毒（持续伤害） |
| `ransom` | 80 | 勒索软件（超高伤害，极慢） |
| `firewall` | 30 | 升级防火墙 |
| `antivirus` | 45 | 杀毒并清除恶意软件 |
| `heal` | 35 | 修复系统（恢复生命值） |
| `status` | - | 查看当前状态 |

## 游戏机制

### 属性系统
- **HP (生命值)** - 降到 0 则游戏结束
- **Firewall (防火墙)** - 吸收部分伤害，减少攻击穿透
- **Credits (积分)** - 用于释放攻击和防御，每秒自动 +1

### 攻击类型
- **显式攻击**（portscan, ddos）：对方可见，伤害高但易被防御
- **隐蔽攻击**（sql, malware, ransom）：对方不可见，高防火墙穿透

### 战斗策略
- 快速压制：连续使用 portscan 快速积累优势
- 偷袭战术：投放 malware 后等待，配合 sql 注入
- 防守反击：先升级 firewall，攒 credits 后放大招 ransom

## 技术实现

### 服务器端 (Go)
- WebSocket 长连接（gorilla/websocket）
- 20Hz 游戏主循环（time.Ticker）
- 房间自动匹配系统
- 线程安全的状态管理（sync.Mutex）
- 代码瀑布流随机生成器

### 客户端 (Python)
- curses 终端 UI 库
- 三窗口布局：状态面板 + 代码流 + 输入框
- 多线程消息处理
- ANSI 彩色文字渲染
- Unicode 血条显示

## 局域网联机

1. 确保两台电脑在同一局域网
2. 在一台电脑上启动服务器
3. 查看服务器 IP：`ifconfig` 或 `ipconfig`
4. 两台电脑都运行客户端，连接到服务器 IP

## 系统要求

- **服务器**：Go 1.16+
- **客户端**：Python 3.6+，支持 curses 的终端（Linux/macOS）
- **网络**：TCP 端口 8080

## 游戏截图

```
┌──────────────────────────────────────────────────────────────────────┐
│====================== HACK BATTLE ======================             │
│                                                                      │
│ [Player1]                            [Player2]                       │
│ HP: [████████████░░░░] 70/100        HP: [████████████████] 100/100  │
│ FW: [████████████████] 100/100       FW: [███████░░░░░░░░░] 45/100   │
│ Credits: 120                         Credits: 85                     │
├──────────────────────────────────────────────────────────────────────┤
│ [SCAN] Player1 scanning Player2's network...                         │
│ Connecting to 192.168.1.100:443...                                   │
│ [OPEN] Port 443 detected - service running                           │
│ Injecting payload: 0xdeadbeef                                        │
│ [DDoS] Player1 launching distributed denial of service!              │
│ SYN flood initiated - packets: 1337                                  │
│ Buffer overflow attempt at address 0xc0ffee                          │
├──────────────────────────────────────────────────────────────────────┤
│ Command: ddos_                                                       │
└──────────────────────────────────────────────────────────────────────┘
```

## 开发计划

- [ ] 更多攻击类型（XSS、CSRF、零日漏洞）
- [ ] 技能冷却系统
- [ ] 排行榜和战绩统计
- [ ] 观战模式
- [ ] 自定义房间号
- [ ] 聊天系统

## 许可证

MIT License - 祝玩得开心！ 🎮💻
