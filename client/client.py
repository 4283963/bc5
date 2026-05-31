#!/usr/bin/env python3
import json
import threading
import time
import sys
import queue
from collections import deque

try:
    import websocket
except ImportError:
    print("Installing websocket-client...")
    import subprocess
    subprocess.check_call([sys.executable, "-m", "pip", "install", "websocket-client"])
    import websocket

try:
    import curses
except ImportError:
    print("curses module not available. This client requires a Unix-like terminal.")
    sys.exit(1)

COLORS = {
    'red': 1,
    'green': 2,
    'yellow': 3,
    'blue': 4,
    'magenta': 5,
    'cyan': 6,
    'white': 7,
    'gray': 8,
    'purple': 9,
}

MAX_CODE_LINES = 100
MAX_QUEUE_SIZE = 200
RENDER_INTERVAL = 0.033
STATUS_RENDER_INTERVAL = 0.1

class DoubleBuffer:
    def __init__(self, maxlen=MAX_CODE_LINES):
        self._front = deque(maxlen=maxlen)
        self._back = deque(maxlen=maxlen)
        self._lock = threading.Lock()
        self._dirty = False
    
    def append(self, item):
        with self._lock:
            self._back.append(item)
            self._dirty = True
    
    def extend(self, items):
        with self._lock:
            self._back.extend(items)
            self._dirty = True
    
    def swap(self):
        with self._lock:
            if not self._dirty:
                return None
            self._front, self._back = self._back, self._front
            self._back.clear()
            self._back.extend(self._front)
            self._dirty = False
            return list(self._front)
    
    def snapshot(self):
        with self._lock:
            return list(self._front)

class AtomicState:
    def __init__(self):
        self._state = None
        self._lock = threading.Lock()
        self._dirty = False
    
    def set(self, state):
        with self._lock:
            self._state = state
            self._dirty = True
    
    def get(self):
        with self._lock:
            self._dirty = False
            return self._state
    
    def is_dirty(self):
        with self._lock:
            return self._dirty

class HackBattleClient:
    def __init__(self, host='localhost', port=8080):
        self.host = host
        self.port = port
        self.ws = None
        self.connected = False
        
        self.code_buffer = DoubleBuffer(maxlen=MAX_CODE_LINES)
        self.game_state = AtomicState()
        self.message_queue = queue.Queue(maxsize=MAX_QUEUE_SIZE)
        
        self.stdscr = None
        self.code_window = None
        self.status_window = None
        self.input_window = None
        self.current_input = ""
        
        self._ws_thread = None
        self._stop_event = threading.Event()
        
        self._last_code_render = []
        self._last_state = None
        self._frame_count = 0
        self._fps = 0
        self._fps_time = time.time()
        
        self.meltdown_active = False
        self.meltdown_target = ""
        self.meltdown_scramble = ""
        self.meltdown_timeout = 0
        self.meltdown_start_time = 0
        
        self.blackout_active = False
        self.blackout_end_time = 0

    def init_colors(self):
        curses.start_color()
        curses.use_default_colors()
        curses.init_pair(1, curses.COLOR_RED, -1)
        curses.init_pair(2, curses.COLOR_GREEN, -1)
        curses.init_pair(3, curses.COLOR_YELLOW, -1)
        curses.init_pair(4, curses.COLOR_BLUE, -1)
        curses.init_pair(5, curses.COLOR_MAGENTA, -1)
        curses.init_pair(6, curses.COLOR_CYAN, -1)
        curses.init_pair(7, curses.COLOR_WHITE, -1)
        curses.init_pair(8, curses.COLOR_WHITE, -1)
        curses.init_pair(9, curses.COLOR_MAGENTA, -1)

    def on_message(self, ws, message):
        if self._stop_event.is_set():
            return
            
        try:
            data = json.loads(message)
            msg_type = data.get('type')
            
            if msg_type == 'code':
                code = data.get('code', {})
                try:
                    self.code_buffer.append(code)
                    self.message_queue.put_nowait(('code', code))
                except queue.Full:
                    pass
            elif msg_type == 'code_batch':
                codes = data.get('codes', [])
                try:
                    self.code_buffer.extend(codes)
                    self.message_queue.put_nowait(('code_batch', codes))
                except queue.Full:
                    pass
            elif msg_type == 'state':
                state = data.get('state')
                self.game_state.set(state)
                try:
                    self.message_queue.put_nowait(('state', state))
                except queue.Full:
                    pass
            elif msg_type == 'meltdown':
                self.meltdown_active = True
                self.meltdown_target = data.get('target', '')
                self.meltdown_scramble = data.get('scramble', '')
                self.meltdown_timeout = data.get('timeout_sec', 10)
                self.meltdown_start_time = time.time()
            elif msg_type == 'blackout':
                self.blackout_active = True
                self.blackout_end_time = time.time() + data.get('duration', 3)
        except Exception:
            pass

    def on_error(self, ws, error):
        if self._stop_event.is_set():
            return
        try:
            self.message_queue.put_nowait(('error', str(error)))
        except queue.Full:
            pass

    def on_close(self, ws, close_status_code, close_msg):
        self.connected = False
        if self._stop_event.is_set():
            return
        try:
            self.message_queue.put_nowait(('system', 'Disconnected from server'))
        except queue.Full:
            pass

    def on_open(self, ws):
        self.connected = True
        if self._stop_event.is_set():
            return
        try:
            self.message_queue.put_nowait(('system', 'Connected to HackBattle server!'))
            self.message_queue.put_nowait(('system', 'Waiting for opponent...'))
        except queue.Full:
            pass

    def connect(self):
        url = f"ws://{self.host}:{self.port}/ws"
        self.ws = websocket.WebSocketApp(
            url,
            on_open=self.on_open,
            on_message=self.on_message,
            on_error=self.on_error,
            on_close=self.on_close
        )
        
        self._ws_thread = threading.Thread(target=self._ws_run, daemon=True)
        self._ws_thread.start()

    def _ws_run(self):
        try:
            self.ws.run_forever(ping_interval=25, ping_timeout=5)
        except Exception:
            pass

    def send_command(self, command):
        if self.ws and self.connected and not self._stop_event.is_set():
            try:
                msg = json.dumps({'type': 'command', 'command': command})
                self.ws.send(msg, opcode=websocket.ABNF.OPCODE_TEXT)
            except Exception:
                pass

    def draw_health_bar(self, window, y, x, width, health, max_health, label):
        bar_width = width - len(label) - 4
        filled = int((health / max_health) * bar_width) if max_health > 0 else 0
        filled = max(0, min(filled, bar_width))
        
        window.addstr(y, x, label, curses.color_pair(7))
        
        if health > max_health * 0.6:
            color = curses.color_pair(2)
        elif health > max_health * 0.3:
            color = curses.color_pair(3)
        else:
            color = curses.color_pair(1)
        
        window.addstr(y, x + len(label) + 1, '[')
        if filled > 0:
            window.addstr(y, x + len(label) + 2, '█' * filled, color)
        if bar_width - filled > 0:
            window.addstr(y, x + len(label) + 2 + filled, '░' * (bar_width - filled), curses.color_pair(8))
        window.addstr(y, x + len(label) + 2 + bar_width, ']')
        window.addstr(y, x + len(label) + bar_width + 4, f"{health}/{max_health}", color)

    def draw_status(self, state):
        if not self.status_window or not state:
            return
        
        self.status_window.erase()
        self.status_window.border(0)
        
        height, width = self.status_window.getmaxyx()
        
        self.status_window.addstr(1, 2, "=" * (width - 4), curses.color_pair(7))
        self.status_window.addstr(1, width // 2 - 6, " HACK BATTLE ", curses.color_pair(6) | curses.A_BOLD)
        
        col_width = (width - 6) // 2
        
        p1 = state.get('player1', {})
        p2 = state.get('player2', {})
        
        p1_name = p1.get('name', 'Player1')
        p2_name = p2.get('name', 'Player2')
        
        self.status_window.addstr(3, 3, f"[{p1_name}]", curses.color_pair(6) | curses.A_BOLD)
        self.status_window.addstr(3, col_width + 3, f"[{p2_name}]", curses.color_pair(5) | curses.A_BOLD)
        
        self.draw_health_bar(self.status_window, 5, 3, col_width - 2, 
                            p1.get('health', 0), 100, "HP:")
        self.draw_health_bar(self.status_window, 5, col_width + 3, col_width - 2, 
                            p2.get('health', 0), 100, "HP:")
        
        self.draw_health_bar(self.status_window, 7, 3, col_width - 2, 
                            p1.get('firewall', 0), 100, "FW:")
        self.draw_health_bar(self.status_window, 7, col_width + 3, col_width - 2, 
                            p2.get('firewall', 0), 100, "FW:")
        
        self.status_window.addstr(9, 3, f"Credits: {p1.get('credits', 0)}", curses.color_pair(3))
        self.status_window.addstr(9, col_width + 3, f"Credits: {p2.get('credits', 0)}", curses.color_pair(3))
        
        p1_attacks = p1.get('attacks', [])
        p2_attacks = p2.get('attacks', [])
        
        if p1_attacks:
            self.status_window.addstr(11, 3, "Active Attacks:", curses.color_pair(1))
            for i, attack in enumerate(p1_attacks[:2]):
                prog = int(attack.get('progress', 0))
                self.status_window.addstr(12 + i, 5, 
                    f"{attack.get('type','')} {prog}%", curses.color_pair(1))
        
        if p2_attacks:
            self.status_window.addstr(11, col_width + 3, "Active Attacks:", curses.color_pair(1))
            for i, attack in enumerate(p2_attacks[:2]):
                prog = int(attack.get('progress', 0))
                self.status_window.addstr(12 + i, col_width + 5, 
                    f"{attack.get('type','')} {prog}%", curses.color_pair(1))
        
        if self._fps > 0:
            self.status_window.addstr(height - 2, width - 15, f"FPS: {self._fps:2d}", curses.color_pair(8))
        
        self.status_window.refresh()

    def draw_code_window(self, lines):
        if not self.code_window:
            return
        
        if self.blackout_active:
            if time.time() >= self.blackout_end_time:
                self.blackout_active = False
            else:
                self._draw_blackout()
                return
        
        height, width = self.code_window.getmaxyx()
        max_lines = height - 2
        
        meltdown_lines = 0
        if self.meltdown_active:
            meltdown_lines = self._draw_meltdown_overlay(width)
            max_lines -= meltdown_lines
        
        display_lines = lines[-max_lines:]
        
        if display_lines == self._last_code_render:
            self.code_window.refresh()
            return
        
        self._last_code_render = list(display_lines)
        
        self.code_window.erase()
        self.code_window.border(0)
        
        if self.meltdown_active:
            self._draw_meltdown_overlay(width)
        
        for i, line in enumerate(display_lines):
            text = line.get('text', '') if isinstance(line, dict) else str(line)
            color_name = line.get('color', 'white') if isinstance(line, dict) else 'white'
            color_idx = COLORS.get(color_name, 7)
            attr = curses.color_pair(color_idx)
            
            if isinstance(line, dict) and line.get('flash'):
                attr |= curses.A_BOLD
            
            display_text = text[:width - 4]
            try:
                self.code_window.addstr(1 + meltdown_lines + i, 2, display_text, attr)
            except Exception:
                pass
        
        self.code_window.refresh()
    
    def _draw_blackout(self):
        if not self.code_window:
            return
        
        height, width = self.code_window.getmaxyx()
        
        self.code_window.erase()
        self.code_window.border(0)
        
        remaining = max(0, int(self.blackout_end_time - time.time()))
        
        for y in range(1, height - 1):
            self.code_window.addstr(y, 1, " " * (width - 2), curses.color_pair(0) | curses.A_REVERSE)
        
        if remaining > 0:
            msg = f" SYSTEM BLACKOUT - REBOOTING: {remaining}s "
            x = max(2, (width - len(msg)) // 2)
            y = height // 2
            try:
                self.code_window.addstr(y, x, msg, curses.color_pair(1) | curses.A_BOLD | curses.A_REVERSE)
            except Exception:
                pass
        
        self.code_window.refresh()
    
    def _draw_meltdown_overlay(self, width):
        overlay_lines = 5
        
        if time.time() - self.meltdown_start_time >= self.meltdown_timeout:
            self.meltdown_active = False
            return 0
        
        remaining = max(0, int(self.meltdown_timeout - (time.time() - self.meltdown_start_time)))
        
        title = f" ⚠ MELTDOWN ACTIVE - TYPE: [{self.meltdown_target}] - {remaining}s "
        self.code_window.addstr(1, 2, "═" * (width - 4), curses.color_pair(1) | curses.A_BOLD)
        self.code_window.addstr(2, max(2, (width - len(title)) // 2 - 1), title, curses.color_pair(1) | curses.A_BOLD)
        self.code_window.addstr(3, 4, self.meltdown_scramble[:width - 6], curses.color_pair(6) | curses.A_BOLD)
        self.code_window.addstr(4, 2, "═" * (width - 4), curses.color_pair(1) | curses.A_BOLD)
        
        return overlay_lines

    def draw_input_window(self):
        if not self.input_window:
            return
        
        self.input_window.erase()
        self.input_window.border(0)
        
        height, width = self.input_window.getmaxyx()
        
        if self.blackout_active:
            self.input_window.addstr(1, 2, "███ TERMINAL OFFLINE ███", curses.color_pair(1) | curses.A_BOLD)
            curses.curs_set(0)
            self.input_window.refresh()
            return
        
        curses.curs_set(1)
        
        if self.meltdown_active:
            prompt = "[CRISIS] Type letters: "
            prompt_color = curses.color_pair(1) | curses.A_BOLD
        else:
            prompt = "Command: "
            prompt_color = curses.color_pair(6) | curses.A_BOLD
        
        self.input_window.addstr(1, 2, prompt, prompt_color)
        
        max_input_len = width - len(prompt) - 4
        
        display_input = self.current_input[-max_input_len:] if len(self.current_input) > max_input_len else self.current_input
        input_color = curses.color_pair(7)
        if self.meltdown_active:
            input_color = curses.color_pair(3) | curses.A_BOLD
        
        self.input_window.addstr(1, 2 + len(prompt), display_input, input_color)
        
        cursor_x = 2 + len(prompt) + len(display_input)
        if cursor_x < width - 2:
            self.input_window.addstr(1, cursor_x, " ")
        
        try:
            self.input_window.move(1, min(cursor_x, width - 2))
        except Exception:
            pass
        
        self.input_window.refresh()

    def process_input(self, ch):
        if self.blackout_active:
            return
        
        if ch == curses.KEY_BACKSPACE or ch == 127 or ch == 8:
            self.current_input = self.current_input[:-1]
        elif ch == 10 or ch == 13:
            if self.current_input.strip():
                cmd = self.current_input.strip()
                if self.meltdown_active:
                    self.code_buffer.append({'text': f"> [ANSWER] {cmd}", 'color': 'yellow'})
                else:
                    self.code_buffer.append({'text': f"> {cmd}", 'color': 'cyan'})
                self.send_command(cmd)
                self.current_input = ""
        elif 32 <= ch <= 126:
            self.current_input += chr(ch)

    def run(self, stdscr):
        self.stdscr = stdscr
        self.init_colors()
        
        stdscr.clear()
        stdscr.refresh()
        stdscr.nodelay(1)
        curses.cbreak()
        stdscr.keypad(1)
        curses.noecho()
        curses.curs_set(1)
        
        height, width = stdscr.getmaxyx()
        
        status_height = 15
        input_height = 3
        code_height = max(height - status_height - input_height, 10)
        
        self.status_window = curses.newwin(status_height, width, 0, 0)
        self.code_window = curses.newwin(code_height, width, status_height, 0)
        self.input_window = curses.newwin(input_height, width, height - input_height, 0)
        
        self.connect()
        
        help_msg = "Commands: scan|portscan|ddos|sql|malware|ransom|firewall|antivirus|heal|status"
        self.code_buffer.append({'text': help_msg, 'color': 'yellow'})
        
        last_status_render = 0
        frames = 0
        
        try:
            while not self._stop_event.is_set():
                loop_start = time.time()
                
                while True:
                    ch = stdscr.getch()
                    if ch == -1:
                        break
                    self.process_input(ch)
                
                while True:
                    try:
                        self.message_queue.get_nowait()
                    except queue.Empty:
                        break
                
                code_lines = self.code_buffer.swap()
                if code_lines is not None:
                    self.draw_code_window(code_lines)
                else:
                    snapshot = self.code_buffer.snapshot()
                    self.draw_code_window(snapshot)
                
                self.draw_input_window()
                
                current_time = time.time()
                if current_time - last_status_render >= STATUS_RENDER_INTERVAL:
                    state = self.game_state.get()
                    if state is not None:
                        self.draw_status(state)
                    last_status_render = current_time
                
                frames += 1
                if current_time - self._fps_time >= 1.0:
                    self._fps = frames
                    frames = 0
                    self._fps_time = current_time
                
                elapsed = time.time() - loop_start
                sleep_time = max(0, RENDER_INTERVAL - elapsed)
                if sleep_time > 0:
                    time.sleep(sleep_time)
                
        except KeyboardInterrupt:
            pass
        finally:
            self._stop_event.set()
            curses.curs_set(1)
            curses.nocbreak()
            stdscr.keypad(0)
            curses.echo()
            if self.ws:
                try:
                    self.ws.close()
                except Exception:
                    pass

def main():
    print("""
╔══════════════════════════════════════════════════════════════╗
║           HACK BATTLE - Cyber Warfare Terminal              ║
╚══════════════════════════════════════════════════════════════╝

Connecting to server...
""")
    
    host = 'localhost'
    port = 8080
    
    if len(sys.argv) >= 2:
        host = sys.argv[1]
    if len(sys.argv) >= 3:
        port = int(sys.argv[2])
    
    client = HackBattleClient(host, port)
    
    try:
        curses.wrapper(client.run)
    except KeyboardInterrupt:
        print("\nDisconnected from HackBattle. Goodbye!")
    except Exception as e:
        print(f"\nError: {e}")
        import traceback
        traceback.print_exc()

if __name__ == '__main__':
    main()
