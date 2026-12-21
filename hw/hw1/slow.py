"""Получить из Tempo самый долгий запрос групповой брони по журналу приложения."""
import json
import sys
from pathlib import Path
from urllib.request import urlopen

out = Path(sys.argv[1])
slow = {}
for line in sys.stdin:
    if not line.startswith("{"):
        continue
    record = json.loads(line)
    if record.get("method") != "POST" or record.get("path") != "/v1/holds/group":
        continue
    if record["duration_ms"] > slow.get("duration_ms", -1):
        slow = record
assert slow, "Нет запросов групповой брони в журнале"
print(slow)
(out / "slow.json").write_text(json.dumps(slow, indent=2) + "\n")
with urlopen("http://localhost:3200/api/v2/traces/" + slow["trace_id"], timeout=10) as response:
    (out / "trace.json").write_text(json.dumps(json.load(response), indent=2) + "\n")
