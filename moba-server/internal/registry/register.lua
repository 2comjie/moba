local node = ARGV[1]
local owner = ARGV[2]
local endpoint = ARGV[3]
local ttl = ARGV[4]
local channel = ARGV[5]
local operation = ARGV[6]

local currentOwner = redis.call("HGET", KEYS[2], node)
local exists = redis.call("HEXISTS", KEYS[1], node) == 1

-- 首次注册抢占空槽位 更新仅允许当前持有者执行
if operation == "register" then
    if currentOwner or exists then
        return 0
    end
    redis.call("HSET", KEYS[2], node, owner)
elseif currentOwner ~= owner or not exists then
    return 0
end

redis.call("HSET", KEYS[1], node, endpoint)
-- HSET 会清除字段级 TTL 必须在写入后重新设置过期时间
redis.call("HEXPIRE", KEYS[1], ttl, "FIELDS", 1, node)
redis.call("HEXPIRE", KEYS[2], ttl, "FIELDS", 1, node)
redis.call("PUBLISH", channel, node)
return 1
