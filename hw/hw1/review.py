"""Проверка контракта V3 на локальном стенде с seed, без оплаты."""
import json
from urllib.request import Request, urlopen
from urllib.error import HTTPError
from uuid import uuid4


def post(path, body, headers=None):
    request = Request("http://localhost:8080/v1/" + path, json.dumps(body).encode(),
                      {"Content-Type": "application/json", **(headers or {})})
    try:
        response = urlopen(request, timeout=5)
    except HTTPError as error:
        response = error
    with response:
        return response.status, json.load(response)


event = "10000000-0000-4000-8000-000000000003"
seat = "30000000-0000-4000-8000-000000000bb9"
user = str(uuid4())
status, admission = post(f"events/{event}/queue/join", {"user_id": user})
assert status == 200
body = dict(user_id=user, event_id=event, sector_id=seat, n=2, prefer_row=1)
key = {"Idempotency-Key": str(uuid4())}
headers = {**key, "X-Admission-Token": admission["token"]}
groups = set()
errors = 0
for name, data, auth, expected in [
    ("создание", body, headers, 201),
    ("повтор", body, headers, 200),
    ("повтор без токена", body, key, 401),
    ("повтор с prefer_row=2", dict(body, prefer_row=2), headers, 409),
    ("новый ключ, prefer_row=0", dict(body, prefer_row=0),
     {**headers, "Idempotency-Key": str(uuid4())}, 422),
]:
    status, result = post("holds/group", data, auth)
    if "group_id" in result:
        groups.add(result["group_id"])
    print(name, "ожидалось", expected, "получено", status,
          result.get("group_id") or result.get("error", {}).get("code"))
    errors += status != expected
for group in groups:
    with urlopen(Request("http://localhost:8080/v1/holds/group/" + group, method="DELETE"), timeout=5) as r:
        assert r.status == 204
raise SystemExit(bool(errors))
