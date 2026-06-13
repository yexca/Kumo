INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-tencent-ua-001', 'user_agent', 'TencentTraveler', 'Tencent', 'Tencent browser and crawler family', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'user_agent' AND value = 'TencentTraveler');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-tencent-ua-002', 'user_agent', 'QQBrowser', 'Tencent', 'QQBrowser crawler and preview clients', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'user_agent' AND value = 'QQBrowser');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-tencent-domain-001', 'domain_suffix', 'qcloud.com', 'Tencent', 'Tencent Cloud infrastructure domain suffix', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'domain_suffix' AND value = 'qcloud.com');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-tencent-cidr-001', 'cidr', '43.128.0.0/10', 'Tencent', 'Tencent Cloud published network range; review before production use', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'cidr' AND value = '43.128.0.0/10');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-alibaba-domain-001', 'domain_suffix', 'aliyuncs.com', 'Alibaba', 'Alibaba Cloud infrastructure domain suffix', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'domain_suffix' AND value = 'aliyuncs.com');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-alibaba-ua-001', 'user_agent', 'Aliyun', 'Alibaba', 'Alibaba Cloud and crawler clients', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'user_agent' AND value = 'Aliyun');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-alibaba-cidr-001', 'cidr', '47.52.0.0/15', 'Alibaba', 'Alibaba Cloud published network range; review before production use', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'cidr' AND value = '47.52.0.0/15');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-baidu-ua-001', 'user_agent', 'Baiduspider', 'Baidu', 'Baidu search crawler', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'user_agent' AND value = 'Baiduspider');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-baidu-domain-001', 'domain_suffix', 'baidu.com', 'Baidu', 'Baidu crawler and preview infrastructure', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'domain_suffix' AND value = 'baidu.com');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-scanner-ua-001', 'user_agent', 'zgrab', 'Scanner', 'Common internet scanner', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'user_agent' AND value = 'zgrab');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-scanner-ua-002', 'user_agent', 'masscan', 'Scanner', 'Common internet scanner', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'user_agent' AND value = 'masscan');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-crawler-ua-001', 'user_agent', 'Bytespider', 'Crawler', 'Common social and content crawler', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'user_agent' AND value = 'Bytespider');

INSERT INTO block_rules(id, type, value, organization, description, source, enabled, created_at, updated_at)
SELECT 'seed-review-domain-001', 'domain_suffix', 'wechat.com', 'SNS Review', 'Social preview and review infrastructure', 'seed', 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE NOT EXISTS (SELECT 1 FROM block_rules WHERE type = 'domain_suffix' AND value = 'wechat.com');
