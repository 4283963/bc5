package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

const (
	TickRate            = 20
	TickInterval        = time.Second / TickRate
	MaxHealth           = 100
	MaxFirewall         = 100
	InitialCredits      = 100
	MeltdownInterval    = 60 * time.Second
	MeltdownTimeout     = 10 * time.Second
	BlackoutDuration    = 3 * time.Second
	TargetChars         = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	HexChars            = "0123456789ABCDEF"
)

type Player struct {
	ID       string
	Name     string
	Health   int
	Firewall int
	Credits  int
	Attacks  []*ActiveAttack
	Malware  []*Malware
	Room     *Room
	Conn     *Connection
}

type ActiveAttack struct {
	Type         string
	Target       string
	Progress     float64
	Speed        float64
	Damage       int
	Cost         int
	Started      time.Time
	Duration     time.Duration
	Detected     bool
	FirewallBypass float64
}

type Malware struct {
	Type        string
	Hidden      bool
	PayloadDone bool
	DamageTick  int
}

type GameState struct {
	Player1 *PlayerState `json:"player1"`
	Player2 *PlayerState `json:"player2"`
	Time    int64        `json:"time"`
}

type PlayerState struct {
	Name     string  `json:"name"`
	Health   int     `json:"health"`
	Firewall int     `json:"firewall"`
	Credits  int     `json:"credits"`
	Attacks  []AttackInfo `json:"attacks"`
}

type AttackInfo struct {
	Type     string  `json:"type"`
	Progress float64 `json:"progress"`
}

func NewPlayer(id, name string, conn *Connection) *Player {
	return &Player{
		ID:       id,
		Name:     name,
		Health:   MaxHealth,
		Firewall: MaxFirewall,
		Credits:  InitialCredits,
		Attacks:  make([]*ActiveAttack, 0),
		Malware:  make([]*Malware, 0),
		Conn:     conn,
	}
}

func (p *Player) ToState() *PlayerState {
	attacks := make([]AttackInfo, len(p.Attacks))
	for i, a := range p.Attacks {
		attacks[i] = AttackInfo{
			Type:     a.Type,
			Progress: a.Progress,
		}
	}
	return &PlayerState{
		Name:     p.Name,
		Health:   p.Health,
		Firewall: p.Firewall,
		Credits:  p.Credits,
		Attacks:  attacks,
	}
}

type MeltdownEvent struct {
	Active      bool
	TargetChars string
	HexScramble string
	StartTime   time.Time
	Winner      *Player
	Resolved    bool
}

type Room struct {
	ID                  string
	Player1             *Player
	Player2             *Player
	State               *GameState
	Ticker              *time.Ticker
	Running             bool
	mu                  sync.Mutex
	CodeStream          chan CodeLine
	lastStateBroadcast  time.Time
	stateTickCounter    int
	lastMeltdown        time.Time
	meltdown            *MeltdownEvent
	player1BlackoutEnd  time.Time
	player2BlackoutEnd  time.Time
}

type CodeLine struct {
	Text      string `json:"text"`
	Color     string `json:"color"`
	Player    string `json:"player"`
	Flash     bool   `json:"flash"`
}

func NewRoom(id string) *Room {
	return &Room{
		ID:         id,
		Ticker:     time.NewTicker(TickInterval),
		Running:    false,
		CodeStream: make(chan CodeLine, 100),
	}
}

func (r *Room) AddPlayer(p *Player) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if r.Player1 == nil {
		r.Player1 = p
		p.Room = r
		return true
	} else if r.Player2 == nil {
		r.Player2 = p
		p.Room = r
		return true
	}
	return false
}

func (r *Room) IsFull() bool {
	return r.Player1 != nil && r.Player2 != nil
}

func (r *Room) Start() {
	if r.Running {
		return
	}
	r.Running = true
	go r.GameLoop()
	go r.CodeGenerator()
}

func (r *Room) GameLoop() {
	for range r.Ticker.C {
		if !r.Running {
			return
		}
		r.Tick()
	}
}

func (r *Room) Tick() {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	
	r.ProcessMeltdown(now)

	r.ProcessAttacks(r.Player1, r.Player2)
	r.ProcessAttacks(r.Player2, r.Player1)
	r.ProcessMalware(r.Player1, r.Player2)
	r.ProcessMalware(r.Player2, r.Player1)
	
	r.stateTickCounter++
	if r.stateTickCounter%2 == 0 {
		r.Player1.Credits += 1
		r.Player2.Credits += 1
	}
	
	if r.stateTickCounter%2 == 0 {
		r.BroadcastState()
	}

	if r.Player1.Health <= 0 || r.Player2.Health <= 0 {
		r.EndGame()
	}
}

func (r *Room) ProcessMeltdown(now time.Time) {
	if r.meltdown == nil {
		if now.Sub(r.lastMeltdown) >= MeltdownInterval {
			r.TriggerMeltdown(now)
		}
		return
	}

	if r.meltdown.Resolved {
		return
	}

	if now.Sub(r.meltdown.StartTime) >= MeltdownTimeout {
		r.ResolveMeltdown(nil)
	}
}

func (r *Room) TriggerMeltdown(now time.Time) {
	targetLen := 3 + rand.Intn(3)
	targetChars := make([]byte, targetLen)
	for i := range targetChars {
		targetChars[i] = TargetChars[rand.Intn(len(TargetChars))]
	}
	
	scrambleLen := 80
	scramble := make([]byte, scrambleLen)
	for i := range scramble {
		if rand.Float64() < 0.15 && len(targetChars) > 0 {
			scramble[i] = targetChars[rand.Intn(len(targetChars))]
		} else {
			scramble[i] = HexChars[rand.Intn(len(HexChars))]
		}
	}
	
	r.meltdown = &MeltdownEvent{
		Active:      true,
		TargetChars: string(targetChars),
		HexScramble: string(scramble),
		StartTime:   now,
		Resolved:    false,
	}
	r.lastMeltdown = now
	
	r.BroadcastMeltdownStart()
}

func (r *Room) BroadcastMeltdownStart() {
	alertMsg := CodeLine{
		Text:  "\n═══════════════════════════════════════════════════════════════",
		Color: "red",
		Flash: true,
	}
	r.BroadcastCode(alertMsg)
	
	alertMsg.Text = "  ⚠⚠⚠  MELTDOWN ALERT - SYSTEM CRISIS IMMINENT  ⚠⚠⚠"
	r.BroadcastCode(alertMsg)
	
	alertMsg.Text = "═══════════════════════════════════════════════════════════════"
	r.BroadcastCode(alertMsg)
	
	r.BroadcastCode(CodeLine{
		Text:  "   SCANNING HEX DUMP - EXTRACT TARGET LETTERS TO NEUTRALIZE:",
		Color: "yellow",
		Flash: true,
	})
	
	r.BroadcastCode(CodeLine{
		Text:  "   " + r.meltdown.HexScramble,
		Color: "cyan",
	})
	
	r.BroadcastCode(CodeLine{
		Text:  fmt.Sprintf("   QUICK! Type the letters: [%s] and press ENTER!", r.meltdown.TargetChars),
		Color: "green",
		Flash: true,
	})
	
	data, _ := json.Marshal(map[string]interface{}{
		"type":        "meltdown",
		"target":      r.meltdown.TargetChars,
		"scramble":    r.meltdown.HexScramble,
		"timeout_sec": int(MeltdownTimeout.Seconds()),
	})
	r.Player1.Conn.Send(data)
	r.Player2.Conn.Send(data)
}

func (r *Room) CheckMeltdownAnswer(player *Player, answer string) bool {
	if r.meltdown == nil || !r.meltdown.Active || r.meltdown.Resolved {
		return false
	}

	normalized := strings.ToUpper(strings.TrimSpace(answer))
	
	if normalized == r.meltdown.TargetChars {
		r.ResolveMeltdown(player)
		return true
	}
	
	return false
}

func (r *Room) ResolveMeltdown(winner *Player) {
	if r.meltdown == nil {
		return
	}
	
	r.meltdown.Resolved = true
	r.meltdown.Active = false
	r.meltdown.Winner = winner
	
	now := time.Now()
	
	if winner != nil {
		var loser *Player
		if winner == r.Player1 {
			loser = r.Player2
			r.player2BlackoutEnd = now.Add(BlackoutDuration)
		} else {
			loser = r.Player1
			r.player1BlackoutEnd = now.Add(BlackoutDuration)
		}
		
		originalFW := loser.Firewall
		loser.Firewall = loser.Firewall / 2
		
		r.BroadcastCode(CodeLine{
			Text:  "\n═══════════════════════════════════════════════════════════════",
			Color: "green",
			Flash: true,
		})
		r.BroadcastCode(CodeLine{
			Text:  fmt.Sprintf("  ✓ %s NEUTRALIZED THE CRISIS FIRST!", winner.Name),
			Color: "green",
			Flash: true,
		})
		r.BroadcastCode(CodeLine{
			Text:  fmt.Sprintf("  ⚡ %s's firewalls compromised: %d → %d", loser.Name, originalFW, loser.Firewall),
			Color: "red",
			Flash: true,
		})
		r.BroadcastCode(CodeLine{
			Text:  fmt.Sprintf("  🌑 %s's terminal BLACKOUT for %.0f seconds!", loser.Name, BlackoutDuration.Seconds()),
			Color: "magenta",
			Flash: true,
		})
		r.BroadcastCode(CodeLine{
			Text:  "═══════════════════════════════════════════════════════════════",
			Color: "green",
			Flash: true,
		})
		
		r.sendBlackout(loser)
	} else {
		r.BroadcastCode(CodeLine{
			Text:  "\n═══════════════════════════════════════════════════════════════",
			Color: "yellow",
			Flash: true,
		})
		r.BroadcastCode(CodeLine{
			Text:  "  ⏰ MELTDOWN TIMEOUT - System self-stabilized",
			Color: "yellow",
			Flash: true,
		})
		r.BroadcastCode(CodeLine{
			Text:  "═══════════════════════════════════════════════════════════════",
			Color: "yellow",
			Flash: true,
		})
	}
	
	go func() {
		time.Sleep(2 * time.Second)
		r.mu.Lock()
		r.meltdown = nil
		r.mu.Unlock()
	}()
}

func (r *Room) sendBlackout(loser *Player) {
	data, _ := json.Marshal(map[string]interface{}{
		"type":      "blackout",
		"duration":  int(BlackoutDuration.Seconds()),
	})
	loser.Conn.Send(data)
}

func (r *Room) IsPlayerBlackedOut(player *Player) bool {
	now := time.Now()
	if player == r.Player1 {
		return now.Before(r.player1BlackoutEnd)
	} else if player == r.Player2 {
		return now.Before(r.player2BlackoutEnd)
	}
	return false
}

func (r *Room) ProcessAttacks(attacker, defender *Player) {
	completed := make([]int, 0)
	
	for i, attack := range attacker.Attacks {
		attack.Progress += attack.Speed
		
		if attack.Progress >= 100 {
			completed = append(completed, i)
			
			actualDamage := attack.Damage
			if !attack.Detected {
				bypass := rand.Float64() + attack.FirewallBypass
				if bypass > 0.5 {
					bypassDamage := float64(attack.Damage) * (0.3 + rand.Float64()*0.4)
					defender.Firewall -= int(bypassDamage)
					actualDamage = attack.Damage / 2
				}
			}
			
			if defender.Firewall > 0 {
				firewallAbsorb := float64(defender.Firewall) / 200.0
				actualDamage = int(float64(actualDamage) * (1 - firewallAbsorb))
				defender.Firewall -= attack.Damage / 4
			}
			
			defender.Health -= actualDamage
			
			r.BroadcastCode(CodeLine{
				Text:  fmt.Sprintf("[!] %s executed %s -> %d damage!", attacker.Name, attack.Type, actualDamage),
				Color: "red",
				Flash: true,
			})
		}
	}
	
	for i := len(completed) - 1; i >= 0; i-- {
		idx := completed[i]
		attacker.Attacks = append(attacker.Attacks[:idx], attacker.Attacks[idx+1:]...)
	}
}

func (r *Room) ProcessMalware(attacker, defender *Player) {
	for _, malware := range defender.Malware {
		if !malware.Hidden {
			continue
		}
		
		if !malware.PayloadDone {
			defender.Health -= malware.DamageTick
			defender.Credits -= malware.DamageTick
			
			if rand.Float64() < 0.05 {
				malware.Hidden = false
				r.BroadcastCode(CodeLine{
					Text:  fmt.Sprintf("[DETECTED] %s found in %s's system!", malware.Type, defender.Name),
					Color: "yellow",
				})
			}
		}
	}
}

func (r *Room) ExecuteCommand(player *Player, command string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.IsPlayerBlackedOut(player) {
		r.sendToPlayer(player, CodeLine{
			Text:  "[BLACKOUT] Terminal offline. System reboot in progress...",
			Color: "red",
			Flash: true,
		})
		return
	}

	trimmed := strings.TrimSpace(command)
	if r.meltdown != nil && r.meltdown.Active && !r.meltdown.Resolved {
		if r.CheckMeltdownAnswer(player, trimmed) {
			return
		}
	}

	cmd := strings.ToLower(trimmed)
	parts := strings.Fields(cmd)
	
	if len(parts) == 0 {
		return
	}

	var target *Player
	if player == r.Player1 {
		target = r.Player2
	} else {
		target = r.Player1
	}

	switch parts[0] {
	case "scan":
		r.handleScan(player, target)
	case "portscan":
		r.handlePortScan(player, target)
	case "ddos":
		r.handleDDoS(player, target)
	case "sql":
		r.handleSQLInject(player, target)
	case "malware":
		r.handleMalware(player, target)
	case "ransom":
		r.handleRansomware(player, target)
	case "firewall":
		r.handleFirewallUp(player)
	case "antivirus":
		r.handleAntivirus(player)
	case "heal":
		r.handleHeal(player)
	case "status":
		r.sendStatus(player)
	case "!meltdown":
		r.TriggerMeltdown(time.Now())
		r.sendToPlayer(player, CodeLine{
			Text:  "[DEBUG] Meltdown event triggered manually!",
			Color: "yellow",
			Flash: true,
		})
	default:
		r.sendToPlayer(player, CodeLine{
			Text:  "Unknown command. Available: scan, portscan, ddos, sql, malware, ransom, firewall, antivirus, heal, status",
			Color: "gray",
		})
	}
}

func (r *Room) handleScan(player, target *Player) {
	cost := 10
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	r.BroadcastCode(CodeLine{
		Text:   fmt.Sprintf("[SCAN] %s scanning %s's network...", player.Name, target.Name),
		Color:  "cyan",
		Player: player.ID,
	})
}

func (r *Room) handlePortScan(player, target *Player) {
	cost := 25
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	attack := &ActiveAttack{
		Type:         "PORT_SCAN",
		Progress:     0,
		Speed:        3.0,
		Damage:       15,
		Cost:         cost,
		Detected:     true,
		FirewallBypass: 0.2,
	}
	player.Attacks = append(player.Attacks, attack)
	
	r.BroadcastCode(CodeLine{
		Text:   fmt.Sprintf("[PORT_SCAN] %s initiating aggressive port scan against %s", player.Name, target.Name),
		Color:  "yellow",
		Flash:  true,
	})
}

func (r *Room) handleDDoS(player, target *Player) {
	cost := 50
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	attack := &ActiveAttack{
		Type:         "DDoS",
		Progress:     0,
		Speed:        1.5,
		Damage:       35,
		Cost:         cost,
		Detected:     true,
		FirewallBypass: 0.1,
	}
	player.Attacks = append(player.Attacks, attack)
	
	r.BroadcastCode(CodeLine{
		Text:   fmt.Sprintf("[DDoS] %s launching distributed denial of service!", player.Name),
		Color:  "red",
		Flash:  true,
	})
}

func (r *Room) handleSQLInject(player, target *Player) {
	cost := 40
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	attack := &ActiveAttack{
		Type:         "SQL_INJECTION",
		Progress:     0,
		Speed:        2.0,
		Damage:       28,
		Cost:         cost,
		Detected:     false,
		FirewallBypass: 0.6,
	}
	player.Attacks = append(player.Attacks, attack)
	
	r.BroadcastCode(CodeLine{
		Text:   fmt.Sprintf("[SQLi] %s exploiting database vulnerabilities...", player.Name),
		Color:  "magenta",
	})
}

func (r *Room) handleMalware(player, target *Player) {
	cost := 60
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	malware := &Malware{
		Type:        "TROJAN",
		Hidden:      true,
		PayloadDone: false,
		DamageTick:  2,
	}
	target.Malware = append(target.Malware, malware)
	
	r.sendToPlayer(player, CodeLine{
		Text:  "[MALWARE] Trojan deployed successfully! Payload will activate soon...",
		Color: "green",
	})
}

func (r *Room) handleRansomware(player, target *Player) {
	cost := 80
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	attack := &ActiveAttack{
		Type:         "RANSOMWARE",
		Progress:     0,
		Speed:        0.8,
		Damage:       50,
		Cost:         cost,
		Detected:     false,
		FirewallBypass: 0.7,
	}
	player.Attacks = append(player.Attacks, attack)
	
	r.sendToPlayer(player, CodeLine{
		Text:  "[RANSOMWARE] Encryption module deployed. This will be devastating...",
		Color: "purple",
		Flash: true,
	})
}

func (r *Room) handleFirewallUp(player *Player) {
	cost := 30
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	player.Firewall += 25
	if player.Firewall > MaxFirewall {
		player.Firewall = MaxFirewall
	}
	
	r.BroadcastCode(CodeLine{
		Text:   fmt.Sprintf("[FIREWALL] %s upgraded defenses! Firewall: %d", player.Name, player.Firewall),
		Color:  "blue",
	})
}

func (r *Room) handleAntivirus(player *Player) {
	cost := 45
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	removed := 0
	for i := len(player.Malware) - 1; i >= 0; i-- {
		if rand.Float64() < 0.7 {
			player.Malware = append(player.Malware[:i], player.Malware[i+1:]...)
			removed++
		}
	}
	
	r.sendToPlayer(player, CodeLine{
		Text:  fmt.Sprintf("[ANTIVIRUS] Scan complete. Removed %d malware threats!", removed),
		Color: "green",
	})
}

func (r *Room) handleHeal(player *Player) {
	cost := 35
	if player.Credits < cost {
		r.sendInsufficientCredits(player)
		return
	}
	player.Credits -= cost
	
	player.Health += 20
	if player.Health > MaxHealth {
		player.Health = MaxHealth
	}
	
	r.BroadcastCode(CodeLine{
		Text:   fmt.Sprintf("[HEAL] %s restored system integrity. Health: %d", player.Name, player.Health),
		Color:  "green",
	})
}

func (r *Room) sendStatus(player *Player) {
	r.sendToPlayer(player, CodeLine{
		Text:  fmt.Sprintf("=== STATUS === Health: %d | Firewall: %d | Credits: %d | Active Attacks: %d",
			player.Health, player.Firewall, player.Credits, len(player.Attacks)),
		Color: "white",
	})
}

func (r *Room) sendInsufficientCredits(player *Player) {
	r.sendToPlayer(player, CodeLine{
		Text:  "[ERROR] Insufficient credits!",
		Color: "red",
	})
}

func (r *Room) BroadcastCode(line CodeLine) {
	if r.Player1 != nil && r.Player1.Conn != nil {
		r.Player1.Conn.SendCode(line)
	}
	if r.Player2 != nil && r.Player2.Conn != nil {
		r.Player2.Conn.SendCode(line)
	}
}

func (r *Room) sendToPlayer(player *Player, line CodeLine) {
	if player.Conn != nil {
		player.Conn.SendCode(line)
	}
}

func (r *Room) BroadcastState() {
	state := &GameState{
		Player1: r.Player1.ToState(),
		Player2: r.Player2.ToState(),
		Time:    time.Now().UnixNano(),
	}
	
	data, _ := json.Marshal(map[string]interface{}{
		"type":  "state",
		"state": state,
	})
	
	if r.Player1 != nil && r.Player1.Conn != nil {
		r.Player1.Conn.Send(data)
	}
	if r.Player2 != nil && r.Player2.Conn != nil {
		r.Player2.Conn.Send(data)
	}
}

func (r *Room) CodeGenerator() {
	codeTemplates := []struct {
		text  string
		color string
	}{
		{"Connecting to %s:443...", "green"},
		{"[OPEN] Port %d detected - service running", "yellow"},
		{"Injecting payload: 0x%x", "cyan"},
		{"SYN flood initiated - packets: %d", "red"},
		{"Buffer overflow attempt at address 0x%x", "magenta"},
		{"SQLi vector: UNION SELECT * FROM users--", "yellow"},
		{"[ALERT] Suspicious traffic from %s", "red"},
		{"Firewall rule added - blocking %s/24", "blue"},
		{"Encryption AES-256 in progress...", "cyan"},
		{"Root privilege escalation successful", "green"},
		{"DNS cache poisoning attempt", "yellow"},
		{"SSL stripping MITM attack active", "red"},
	}
	
	baseDelay := 100
	congestionCount := 0
	
	for r.Running {
		backpressure := false
		if r.Player1 != nil && r.Player1.Conn != nil && r.Player1.Conn.stats.Backpressure {
			backpressure = true
		}
		if r.Player2 != nil && r.Player2.Conn != nil && r.Player2.Conn.stats.Backpressure {
			backpressure = true
		}
		
		if backpressure {
			congestionCount++
			if congestionCount > 5 {
				baseDelay = 300
			}
		} else {
			congestionCount = 0
			baseDelay = 100
		}
		
		template := codeTemplates[rand.Intn(len(codeTemplates))]
		var text string
		if strings.Contains(template.text, "%d") {
			text = fmt.Sprintf(template.text, rand.Intn(65535))
		} else if strings.Contains(template.text, "%x") {
			text = fmt.Sprintf(template.text, rand.Int63n(0xffffffff))
		} else if strings.Contains(template.text, "%s") {
			ips := []string{"192.168.1.100", "10.0.0.50", "172.16.0.25", "192.168.0.1"}
			text = fmt.Sprintf(template.text, ips[rand.Intn(len(ips))])
		} else {
			text = template.text
		}
		
		r.BroadcastCode(CodeLine{
			Text:  text,
			Color: template.color,
		})
		
		time.Sleep(time.Duration(baseDelay+rand.Intn(100)) * time.Millisecond)
	}
}

func (r *Room) EndGame() {
	r.Running = false
	
	var winner, loser string
	if r.Player1.Health <= 0 {
		winner = r.Player2.Name
		loser = r.Player1.Name
	} else {
		winner = r.Player1.Name
		loser = r.Player2.Name
	}
	
	r.BroadcastCode(CodeLine{
		Text:  fmt.Sprintf("\n===== GAME OVER ====="),
		Color: "white",
		Flash: true,
	})
	r.BroadcastCode(CodeLine{
		Text:  fmt.Sprintf("WINNER: %s has hacked %s's system!", winner, loser),
		Color: "green",
		Flash: true,
	})
}
