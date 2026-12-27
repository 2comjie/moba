-- 单 Key GCRA 限流脚本（微秒精度 兼容 Redis Cluster）
-- KEYS[1]: 限流键
-- ARGV[1]: 窗口微秒数 (window_us)
-- ARGV[2]: 窗口内允许次数 (limit 同时作为 burst 上限)
-- 返回: {allowed (0|1), remaining, retry_after_us}

local window_us = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
if not window_us or window_us <= 0 or not limit or limit <= 0 then
    return {1, 0, 0}
end

local t = redis.call('TIME')
local now_us = tonumber(t[1]) * 1000000 + tonumber(t[2])

local emission = math.floor(window_us / limit)
if emission < 1 then
    emission = 1
end
local dvt = emission * limit

local tat = tonumber(redis.call('GET', KEYS[1]))
if not tat or tat < now_us then
    tat = now_us
end

local new_tat = tat + emission
local allow_at = new_tat - dvt
if now_us < allow_at then
    return {0, 0, allow_at - now_us}
end

local ttl_ms = math.ceil((new_tat - now_us) / 1000)
if ttl_ms < 1000 then
    ttl_ms = 1000
end
redis.call('SET', KEYS[1], tostring(new_tat), 'PX', ttl_ms)

local remaining = math.floor((now_us + dvt - new_tat) / emission)
if remaining < 0 then
    remaining = 0
end
return {1, remaining, 0}
