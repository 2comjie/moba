local previous = redis.call('HGET', KEYS[1], ARGV[1])
redis.call('HSET', KEYS[1], ARGV[1], ARGV[2])
local expiry = redis.call('HEXPIRE', KEYS[1], ARGV[3], 'FIELDS', 1, ARGV[1])

-- 仅在旧归属被新连接顶替时发布失效通知 同连接重复绑定跳过广播
if previous and previous ~= ARGV[2] then
    local ok, route = pcall(cjson.decode, previous)
    if ok and type(route) == 'table' and type(route.token) == 'string' then
        redis.call('PUBLISH', ARGV[4], cjson.encode({uid = ARGV[1], old_token = route.token}))
    end
end

return expiry
