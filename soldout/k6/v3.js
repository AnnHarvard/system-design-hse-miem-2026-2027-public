// HW1 V3. Событие 3, два сидячих сектора lite. Запуск через hw/hw1/run-v3.sh.
import http from 'k6/http';
import exec from 'k6/execution';
import { check } from 'k6';
import { Rate, Counter, Trend } from 'k6/metrics';
import { BASE_URL, EVENT_ID, EVENT_NO, SEATS_PER_EVENT, uuid, sectorID } from './lib.js';

const serverErrors = new Rate('v3_5xx');
const booked = new Rate('v3_booked');
const purchases = new Counter('v3_purchases');
const limits = { join: 100, group: 150, replay: 100, release: 100, order: 100, pay: 1000, tickets: 100 };
const latency = {};
const thresholds = {
  v3_5xx: ['rate==0'], v3_booked: ['rate>=0.95'], checks: ['rate==1'],
  dropped_iterations: ['count==0'], v3_purchases: ['count>0'],
};
for (const name in limits) {
  latency[name] = new Trend('v3_' + name, true);
  thresholds['v3_' + name] = [`p(99)<${limits[name]}`];
}
export const options = {
  scenarios: { friends: {
    executor: 'constant-arrival-rate', rate: 100, timeUnit: '1s', duration: '30s',
    preAllocatedVUs: 60, maxVUs: 120,
  } },
  thresholds,
  summaryTrendStats: ['count', 'p(50)', 'p(95)', 'p(99)', 'max'],
};

export function setup() {
  if (EVENT_NO !== 3 || !EVENT_ID.endsWith('000003') || SEATS_PER_EVENT !== 4000) {
    throw new Error('Нужны EVENT_NO=3, EVENT_ID мероприятия 3 и SEATS_PER_EVENT=4000');
  }
}

function call(name, method, path, data, headers, expected) {
  const r = http.request(method, BASE_URL + '/v1/' + path, data ? JSON.stringify(data) : null, {
    headers: { 'Content-Type': 'application/json', ...headers }, tags: { name },
  });
  latency[name].add(r.timings.duration);
  serverErrors.add(r.status >= 500 && r.status < 600);
  const conflict = name === 'group' && r.status === 409 && r.json('error.code') === 'no_adjacent_seats';
  check(r, { [name + ' status']: res => res.status === expected || conflict });
  if (name === 'group') booked.add(r.status === 201);
  return r.status === expected ? r : null;
}

export default function () {
  const i = exec.scenario.iterationInTest;
  const user_id = uuid();
  const sector_id = sectorID(1 + i % 2);
  const n = 2 + i % 3;
  const admission = call('join', 'POST', `events/${EVENT_ID}/queue/join`, { user_id }, {}, 200);
  if (!admission) return;
  const body = { user_id, event_id: EVENT_ID, sector_id, n, prefer_row: 1 };
  const headers = { 'X-Admission-Token': admission.json('token'), 'Idempotency-Key': uuid() };
  const res = call('group', 'POST', 'holds/group', body, headers, 201);
  if (!res) return;
  const group = res.json();
  const group_id = group.group_id;
  const ids = group.holds.map(h => h.seat_id).sort((a, b) => a - b);
  const start = 2 * SEATS_PER_EVENT + (i % 2) * 1000 + (group.row - 1) * 50 + 1;
  check(group, {
    'N adjacent in requested sector': g => g.sector_id === sector_id && g.row >= 1 && g.row <= 20 &&
      ids.length === n && ids[0] >= start && ids[n - 1] < start + 50 && ids.every((id, j) => id === ids[0] + j),
    'same group and buyer': g => g.holds.every(h => h.group_id === group_id && h.user_id === user_id && h.event_id === EVENT_ID),
  });
  // Чередуем сектора в каждой паре из 20 запросов, независимо от размера группы.
  if (i % 20 === 2 || i % 20 === 13) {
    const repeat = call('replay', 'POST', 'holds/group', body, headers, 200);
    if (repeat) check(repeat, { 'same group on replay': r => r.json('group_id') === group_id });
  }
  if (i % 20 !== 0 && i % 20 !== 11) {
    call('release', 'DELETE', 'holds/group/' + group_id, null, {}, 204);
    return;
  }
  const order = call('order', 'POST', 'orders', { user_id, group_id }, { 'Idempotency-Key': uuid() }, 201);
  if (!order) return;
  const paid = call('pay', 'POST', `orders/${order.json('id')}/pay`, null, { 'Idempotency-Key': uuid() }, 200);
  if (!paid) return;
  check(paid, { 'paid for N seats': r => r.json('status') === 'paid' && r.json('amount_minor') === n * 500000 });
  const tickets = call('tickets', 'GET', `users/${user_id}/tickets`, null, {}, 200);
  if (!tickets) return;
  const seats = tickets.json('tickets').map(t => t.seat_id);
  if (check(seats, { 'tickets match hold': a => a.length === n && ids.every(id => a.includes(id)) })) purchases.add(1);
}
