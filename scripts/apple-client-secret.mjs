#!/usr/bin/env node
// Prints the "client secret" Keycloak sends to Apple: an ES256 JWT signed with
// your Sign in with Apple key (.p8). Apple rejects secrets valid for more than
// 6 months, so regenerate and update Keycloak before it expires.
//
//   APPLE_TEAM_ID=ABCDE12345 APPLE_KEY_ID=XYZ987ABCD APPLE_SERVICES_ID=com.example.folio.signin \
//     node scripts/apple-client-secret.mjs ~/Downloads/AuthKey_XYZ987ABCD.p8 [days<=180]
//
// Node's built-in crypto only; the key never leaves this machine.
import { createPrivateKey, sign } from 'node:crypto';
import { readFileSync } from 'node:fs';

const MAX_DAYS = 180;
const [keyPath, daysArg] = process.argv.slice(2);
const { APPLE_TEAM_ID: teamId, APPLE_KEY_ID: keyId, APPLE_SERVICES_ID: servicesId } = process.env;
if (!keyPath || !teamId || !keyId || !servicesId) {
  console.error('usage: APPLE_TEAM_ID=… APPLE_KEY_ID=… APPLE_SERVICES_ID=… node scripts/apple-client-secret.mjs <AuthKey.p8> [days<=180]');
  process.exit(2);
}
const days = daysArg === undefined ? MAX_DAYS : Number(daysArg);
if (!Number.isInteger(days) || days < 1 || days > MAX_DAYS) {
  console.error(`days must be an integer between 1 and ${MAX_DAYS}`);
  process.exit(2);
}

const b64url = (v) => Buffer.from(typeof v === 'string' ? v : JSON.stringify(v)).toString('base64url');
const now = Math.floor(Date.now() / 1000);
const header = { alg: 'ES256', kid: keyId, typ: 'JWT' };
const claims = { iss: teamId, iat: now, exp: now + days * 86400, aud: 'https://appleid.apple.com', sub: servicesId };
const input = `${b64url(header)}.${b64url(claims)}`;
// JWS wants the raw r||s signature (IEEE P1363), not DER.
const signature = sign('sha256', Buffer.from(input), {
  key: createPrivateKey(readFileSync(keyPath)),
  dsaEncoding: 'ieee-p1363',
}).toString('base64url');

process.stdout.write(`${input}.${signature}\n`);
console.error(`expires ${new Date(claims.exp * 1000).toISOString()} (${days} days): renew in Keycloak before then`);
