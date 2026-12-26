local node = ARGV[1]
local owner = ARGV[2]
local channel = ARGV[3]

if redis.call("HGET", KEYS[2], node) ~= owner then
    return 0
end

redis.call("HDEL", KEYS[1], node)
redis.call("HDEL", KEYS[2], node)
redis.call("PUBLISH", channel, node)
return 1
