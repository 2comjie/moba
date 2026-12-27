// GoLand HTTP Client 预请求脚本 需要 Node.js 20+ 由环境配置 nodePath 指定路径
// 按环境和平台复用游客账号 Token 失效或清库后自动续期重登 并生成 /client/* 的 PoP 签名头
function resolveHeader(name, envKey, fallback) {
    const header = request.headers.findByName(name);
    if (header) {
        const raw = header.getRawValue();
        if (raw && !raw.startsWith("{{auth_")) {
            return header.tryGetSubstitutedValue();
        }
    }
    return request.environment.get(envKey) || fallback;
}

const baseUrl = request.environment.get("baseUrl");
const platform = resolveHeader("X-Platform", "platform", "iOS");
const appVersion = resolveHeader("X-App-Version", "appVersion", "1.0.0");
const resVersion = resolveHeader("X-Res-Version", "resVersion", "1.0.0");
const deviceOs = resolveHeader("X-Device-Os", "deviceOs", "iOS 19.0");

const authKey = "moba.http.auth:v1:" + baseUrl + ":" + platform;
const auth = JSON.parse(execFileSync(request.environment.get("nodePath"), ["--input-type=module", "-e", String.raw`
import { createHash, createPrivateKey, generateKeyPairSync, randomUUID, sign } from 'node:crypto';

const input = JSON.parse(process.env.MOBA_HTTP_REQUEST);
let state = input.state;
if (!state) {
    const keys = generateKeyPairSync('ed25519');
    state = {
        deviceId: randomUUID(),
        privateKey: keys.privateKey.export({ type: 'pkcs8', format: 'pem' }),
        publicKey: keys.publicKey.export({ format: 'jwk' }).x,
        guestId: ''
    };
}

const baseHeaders = {
    'Content-Type': 'application/json',
    'X-Platform': input.platform,
    'X-Device-Id': state.deviceId,
    'X-App-Version': input.appVersion,
    'X-Res-Version': input.resVersion,
    'X-Device-Os': input.deviceOs
};

async function postLogin(body) {
    const resp = await fetch(new URL('/open/account/login', input.baseUrl), {
        method: 'POST',
        headers: baseHeaders,
        body: JSON.stringify(body),
        signal: AbortSignal.timeout(15000)
    });
    if (!resp.ok) throw new Error('鉴权请求 HTTP ' + resp.status);
    return await resp.json();
}

const nowSec = Math.floor(Date.now() / 1000);
if (state.session && state.session.accessExpiresAtSec - nowSec <= 30) {
    let renewed = false;
    if (state.session.loginToken && state.session.loginExpiresAtSec - nowSec > 30) {
        const res = await postLogin({
            login_type: 2,
            sign_public_key: state.publicKey,
            http_token_login: { token: state.session.loginToken }
        });
        if (res.code === 0 && res.data) {
            state.session = {
                uid: String(res.data.uid),
                openId: res.data.open_id || state.guestId,
                loginToken: res.data.token || state.session.loginToken,
                loginExpiresAtSec: res.data.expires_at_sec || state.session.loginExpiresAtSec,
                accessToken: res.data.access_token,
                accessExpiresAtSec: res.data.access_expires_at_sec
            };
            renewed = true;
        }
    }
    if (!renewed) {
        state.session = undefined;
    }
}

if (!state.session) {
    let res = await postLogin({
        login_type: 1,
        sign_public_key: state.publicKey,
        guest_login: { guest_id: state.guestId }
    });
    // 本地清库后缓存的 guestId 会失效 自动清空并重新注册游客
    if ((res.code !== 0 || !res.data) && state.guestId) {
        state.guestId = '';
        res = await postLogin({
            login_type: 1,
            sign_public_key: state.publicKey,
            guest_login: { guest_id: '' }
        });
    }
    if (res.code !== 0 || !res.data) {
        throw new Error('登录失败 code ' + res.code + ' msg ' + (res.msg || ''));
    }
    state.guestId = res.data.open_id || state.guestId;
    state.session = {
        uid: String(res.data.uid),
        openId: state.guestId,
        loginToken: res.data.token || '',
        loginExpiresAtSec: res.data.expires_at_sec || 0,
        accessToken: res.data.access_token,
        accessExpiresAtSec: res.data.access_expires_at_sec
    };
}

const target = new URL(input.url);
const body = (input.body || '')
    .replaceAll('{{auth_login_token}}', state.session.loginToken)
    .replaceAll('{{auth_public_key}}', state.publicKey)
    .replaceAll('{{auth_open_id}}', state.session.openId);

const ts = String(Math.floor(Date.now() / 1000));
const tkSum = createHash('sha256').update(state.session.accessToken, 'utf8').digest('hex');
const bodySum = createHash('sha256').update(body, 'utf8').digest('hex');
const payload = [
    input.method.toUpperCase(),
    target.pathname,
    ts,
    input.platform,
    state.deviceId,
    input.appVersion,
    input.resVersion,
    input.deviceOs,
    tkSum,
    bodySum
].join('\n');
const sig = sign(null, Buffer.from(payload, 'utf8'), createPrivateKey(state.privateKey)).toString('base64url');

process.stdout.write(JSON.stringify({
    state,
    vars: {
        auth_platform: input.platform,
        auth_device_id: state.deviceId,
        auth_app_version: input.appVersion,
        auth_res_version: input.resVersion,
        auth_device_os: input.deviceOs,
        auth_uid: state.session.uid,
        auth_open_id: state.session.openId,
        auth_login_token: state.session.loginToken,
        auth_public_key: state.publicKey,
        auth_access_token: state.session.accessToken,
        auth_authorization: 'PoP ' + state.session.accessToken,
        auth_ts: ts,
        auth_sign: sig
    }
}));
`], {
    env: {
        MOBA_HTTP_REQUEST: JSON.stringify({
            baseUrl,
            platform,
            appVersion,
            resVersion,
            deviceOs,
            url: request.url.tryGetSubstituted(),
            method: request.method,
            body: request.body.tryGetSubstituted() || "",
            state: client.global.get(authKey)
        })
    },
    timeout: 35000
}));

client.global.set(authKey, auth.state);
for (const [name, value] of Object.entries(auth.vars)) {
    request.variables.set(name, value);
}
