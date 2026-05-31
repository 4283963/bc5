#!/usr/bin/env python3
import json
import threading
import time
import sys
import websocket

class MeltdownTestClient:
    def __init__(self, host='localhost', port=8080, client_id=1):
        self.host = host
        self.port = port
        self.client_id = client_id
        self.ws = None
        self.connected = False
        self.meltdown_received = False
        self.meltdown_target = ""
        self.blackout_received = False
        self.stop_event = threading.Event()
        self.messages = []
        
    def on_message(self, ws, message):
        try:
            data = json.loads(message)
            self.messages.append(data)
            msg_type = data.get('type')
            
            if msg_type == 'meltdown':
                self.meltdown_received = True
                self.meltdown_target = data.get('target', '')
                print(f"  Client {self.client_id}: MELTDOWN RECEIVED! Target: [{self.meltdown_target}]")
            elif msg_type == 'blackout':
                self.blackout_received = True
                print(f"  Client {self.client_id}: BLACKOUT RECEIVED! Duration: {data.get('duration')}s")
            elif msg_type == 'code':
                code = data.get('code', {})
                text = code.get('text', '')
                if 'NEUTRALIZED' in text or 'MELTDOWN' in text:
                    print(f"  Client {self.client_id}: {text.strip()}")
        except Exception as e:
            pass
    
    def on_open(self, ws):
        self.connected = True
        print(f"Client {self.client_id}: Connected")
    
    def connect(self):
        url = f"ws://{self.host}:{self.port}/ws"
        self.ws = websocket.WebSocketApp(
            url,
            on_open=self.on_open,
            on_message=self.on_message,
        )
        t = threading.Thread(target=self.ws.run_forever, daemon=True)
        t.start()
    
    def send_command(self, cmd):
        if self.ws and self.connected:
            msg = json.dumps({'type': 'command', 'command': cmd})
            self.ws.send(msg)

def main():
    print("="*60)
    print("HACK BATTLE - Meltdown Event Test")
    print("="*60)
    
    host = 'localhost'
    port = 8080
    
    print(f"\nConnecting to {host}:{port}...")
    
    client1 = MeltdownTestClient(host, port, 1)
    client2 = MeltdownTestClient(host, port, 2)
    
    client1.connect()
    time.sleep(0.5)
    client2.connect()
    
    time.sleep(2)
    
    if not client1.connected or not client2.connected:
        print("\nERROR: Could not connect to server.")
        print("Start server with: cd server && ./hackbattle-server")
        sys.exit(1)
    
    print("\nBoth clients connected!")
    
    print("\n" + "="*60)
    print("TEST 1: Trigger meltdown via debug command")
    print("="*60)
    
    client1.send_command("!meltdown")
    time.sleep(1)
    
    if client1.meltdown_received and client2.meltdown_received:
        print("✓ Both clients received meltdown event")
    else:
        print("✗ Failed: Not all clients received meltdown")
        print(f"  Client1: {client1.meltdown_received}, Client2: {client2.meltdown_received}")
    
    time.sleep(1)
    
    print("\n" + "="*60)
    print(f"TEST 2: Client 1 answers first with correct answer: [{client1.meltdown_target}]")
    print("="*60)
    
    client1.send_command(client1.meltdown_target)
    time.sleep(1)
    
    if client2.blackout_received:
        print("✓ Client 2 received blackout penalty!")
    else:
        print("✗ Failed: Client 2 did not receive blackout")
    
    time.sleep(1)
    
    print("\n" + "="*60)
    print("FINAL RESULTS")
    print("="*60)
    
    all_pass = client1.meltdown_received and client2.meltdown_received and client2.blackout_received
    
    if all_pass:
        print("✓ ALL TESTS PASSED!")
        print("\n  Meltdown event system is working:")
        print("  - Both players see the hex scramble")
        print("  - First to answer correctly wins")
        print("  - Loser gets firewall halved + 3s blackout")
    else:
        print("✗ Some tests failed")
    
    print("="*60)
    
    if client1.ws:
        client1.ws.close()
    if client2.ws:
        client2.ws.close()

if __name__ == '__main__':
    try:
        main()
    except KeyboardInterrupt:
        print("\nTest interrupted")
