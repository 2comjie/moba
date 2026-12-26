local node = ARGV[1]
local owner = ARGV[2]
local ttl = ARGV[3]
local endpoint = ARGV[4]

if redis.call("HGET", KEYS[2], node) ~= owner or redis.call("HEXISTS", KEYS[1], node) == 0 then
    return 0
end

-- 续租捎带刷新节点负载信息 不触发 PUBLISH 广播风暴
if endpoint ~= nil and endpoint ~= "" then
    redis.call("HSET", KEYS[1], node, endpoint)
end

redis.call("HEXPIRE", KEYS[1], ttl, "FIELDS", 1, node)
redis.call("HEXPIRE", KEYS[2], ttl, "FIELDS", 1, node)
return 1
