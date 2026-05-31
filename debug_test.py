#!/usr/bin/env python3
import json
import threading
import time
import sys
import websocket

def main():
    host = 'localhost'
    port = 8080
    
    messages1 = []
    messages2 = []
    
    def on_msg1(ws, msg):
        data = json.loads(msg)
        messages1.append(data)
        print(f"  C1 {data.get('type')}: {str(data)[:80]}")
    
    def on_msg2(ws, msg):
        data = json.loads(msg)
        messages2.append(data)
        print(f"  C2 {data.get('type')}: {str(data)[:80]}")
    
    ws1 = websocket.WebSocketApp(f"ws://{host}:{port}/ws", on_message=on_msg1)
    ws2 = websocket.WebSocketApp(f"ws://{host}:{port}/ws", on_message=on_msg2)
    
    t1 = threading.Thread(target=ws1.run_forever, daemon=True)
    t2 = threading.Thread(target=ws2.run_forever, daemon=True)
    
    t1.start()
    time.sleep(0.5)
    t2.start()
    time.sleep(2)
    
    print("\nSending !meltdown command from C1")
    ws1.send(json.dumps({'type': 'command', 'command': '!meltdown'}))
    
    time.sleep(3)
    
    meltdown1 = any(m.get('type') == 'meltdown' for m in messages1)
    meltdown2 = any(m.get('type') == 'meltdown' for m in messages2)
    
    print(f"\nC1 received meltdown: {meltdown1}")
    print(f"C2 received meltdown: {meltdown2}")
    
    ws1.close()
    ws2.close()

if __name__ == '__main__':
    main()
