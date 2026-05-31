#!/usr/bin/env python3
import json
import threading
import time
import sys
import websocket

STRESS_COMMANDS = [
    'scan', 'portscan', 'ddos', 'sql', 'malware', 'ransom',
    'firewall', 'antivirus', 'heal', 'status'
]

class StressClient:
    def __init__(self, host='localhost', port=8080, client_id=1):
        self.host = host
        self.port = port
        self.client_id = client_id
        self.ws = None
        self.message_count = 0
        self.code_count = 0
        self.state_count = 0
        self.error_count = 0
        self.connected = False
        self.stop_event = threading.Event()
        self.last_message_time = time.time()
        
    def on_message(self, ws, message):
        self.message_count += 1
        self.last_message_time = time.time()
        try:
            data = json.loads(message)
            msg_type = data.get('type')
            if msg_type == 'code' or msg_type == 'code_batch':
                self.code_count += 1
            elif msg_type == 'state':
                self.state_count += 1
        except:
            self.error_count += 1
    
    def on_error(self, ws, error):
        self.error_count += 1
    
    def on_close(self, ws, close_status_code, close_msg):
        self.connected = False
    
    def on_open(self, ws):
        self.connected = True
        print(f"Client {self.client_id}: Connected")
    
    def connect(self):
        url = f"ws://{self.host}:{self.port}/ws"
        self.ws = websocket.WebSocketApp(
            url,
            on_open=self.on_open,
            on_message=self.on_message,
            on_error=self.on_error,
            on_close=self.on_close
        )
        t = threading.Thread(target=self.ws.run_forever, daemon=True)
        t.start()
    
    def send_command(self, cmd):
        if self.ws and self.connected:
            msg = json.dumps({'type': 'command', 'command': cmd})
            try:
                self.ws.send(msg)
            except:
                self.error_count += 1
    
    def stress_test(self, commands_per_second=10, duration=5):
        print(f"\nClient {self.client_id}: Starting stress test ({commands_per_second} cmd/s for {duration}s)...")
        
        import random
        start_time = time.time()
        commands_sent = 0
        
        while time.time() - start_time < duration and not self.stop_event.is_set():
            cmd = random.choice(STRESS_COMMANDS)
            self.send_command(cmd)
            commands_sent += 1
            time.sleep(1.0 / commands_per_second)
        
        print(f"Client {self.client_id}: Stress test complete. Sent {commands_sent} commands")
        return commands_sent
    
    def get_stats(self):
        return {
            'messages': self.message_count,
            'codes': self.code_count,
            'states': self.state_count,
            'errors': self.error_count,
            'connected': self.connected
        }

def main():
    print("="*60)
    print("HACK BATTLE - Stress Test")
    print("="*60)
    
    host = 'localhost'
    port = 8080
    
    if len(sys.argv) >= 2:
        host = sys.argv[1]
    
    print(f"\nConnecting to {host}:{port}...")
    
    client1 = StressClient(host, port, 1)
    client2 = StressClient(host, port, 2)
    
    client1.connect()
    time.sleep(0.5)
    client2.connect()
    
    time.sleep(2)
    
    if not client1.connected or not client2.connected:
        print("\nERROR: Could not connect to server. Is the server running?")
        print("\nStart server with: cd server && ./hackbattle-server")
        sys.exit(1)
    
    print("\nBoth clients connected! Game started.")
    print("Waiting for initial data flow...")
    time.sleep(2)
    
    print("\n" + "="*60)
    print("STRESS TEST 1: Normal load (2 cmd/s each, 5s)")
    print("="*60)
    
    t1 = threading.Thread(target=client1.stress_test, args=(2, 5), daemon=True)
    t2 = threading.Thread(target=client2.stress_test, args=(2, 5), daemon=True)
    
    t1.start()
    t2.start()
    t1.join()
    t2.join()
    
    time.sleep(2)
    print_stats(client1, client2)
    
    print("\n" + "="*60)
    print("STRESS TEST 2: High load (10 cmd/s each, 5s)")
    print("="*60)
    
    t1 = threading.Thread(target=client1.stress_test, args=(10, 5), daemon=True)
    t2 = threading.Thread(target=client2.stress_test, args=(10, 5), daemon=True)
    
    t1.start()
    t2.start()
    t1.join()
    t2.join()
    
    time.sleep(2)
    print_stats(client1, client2)
    
    print("\n" + "="*60)
    print("STRESS TEST 3: Extreme load (50 cmd/s each, 3s)")
    print("="*60)
    
    t1 = threading.Thread(target=client1.stress_test, args=(50, 3), daemon=True)
    t2 = threading.Thread(target=client2.stress_test, args=(50, 3), daemon=True)
    
    t1.start()
    t2.start()
    t1.join()
    t2.join()
    
    time.sleep(3)
    print_stats(client1, client2)
    
    print("\n" + "="*60)
    print("FINAL VERIFICATION: Checking for deadlock (5s)")
    print("="*60)
    
    start_time = time.time()
    initial_codes = client1.code_count
    initial_states = client1.state_count
    
    while time.time() - start_time < 5:
        time.sleep(1)
        elapsed = int(time.time() - start_time)
        new_codes = client1.code_count - initial_codes
        new_states = client1.state_count - initial_states
        print(f"  {elapsed}s: +{new_codes} code msgs, +{new_states} state msgs")
    
    print("\n" + "="*60)
    final_codes = client1.code_count - initial_codes
    final_states = client1.state_count - initial_states
    
    if final_codes > 0 and final_states > 0 and client1.connected and client2.connected:
        print("✓ PASS: Data still flowing, no deadlock!")
        print("✓ PASS: Both clients still connected")
        print("\nFIX VERIFIED: The performance issues have been resolved.")
    else:
        print("✗ FAIL: Possible issues detected")
        if final_codes == 0:
            print("  - No code messages received in 5s")
        if final_states == 0:
            print("  - No state messages received in 5s")
        if not client1.connected or not client2.connected:
            print("  - One or both clients disconnected")
    
    print("="*60)
    
    client1.stop_event.set()
    client2.stop_event.set()
    
    if client1.ws:
        client1.ws.close()
    if client2.ws:
        client2.ws.close()

def print_stats(c1, c2):
    print("\n  Client 1:", c1.get_stats())
    print("  Client 2:", c2.get_stats())
    
    if c1.error_count == 0 and c2.error_count == 0:
        print("  ✓ No errors")
    else:
        print(f"  ⚠ Errors: C1={c1.error_count}, C2={c2.error_count}")

if __name__ == '__main__':
    try:
        main()
    except KeyboardInterrupt:
        print("\nTest interrupted by user")
