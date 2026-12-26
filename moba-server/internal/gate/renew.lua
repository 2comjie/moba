local fields = {}
local lost = {}

for i = 2, #ARGV, 2 do
    local uid = ARGV[i]
    if redis.call('HGET', KEYS[1], uid) == ARGV[i + 1] then
        fields[#fields + 1] = uid
    else
        lost[#lost + 1] = uid
    end
end

if #fields > 0 then
    local results = redis.call('HEXPIRE', KEYS[1], ARGV[1], 'FIELDS', #fields, unpack(fields))
    for i, result in ipairs(results) do
        if result ~= 1 then
            lost[#lost + 1] = fields[i]
        end
    end
end
return lost
