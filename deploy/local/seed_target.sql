-- 端到端验证目标库种子数据（全部为合成数据，非真实个人信息）
CREATE TABLE t_customer (
  id BIGINT PRIMARY KEY,
  cust_name VARCHAR(64) NOT NULL,
  id_card_no VARCHAR(18),
  mobile VARCHAR(20),
  email VARCHAR(128),
  bank_card_no VARCHAR(32),
  password_hash VARCHAR(128),
  home_address VARCHAR(256),
  client_ip VARCHAR(45),
  remark VARCHAR(500)
);
COMMENT ON TABLE t_customer IS '客户主表';
COMMENT ON COLUMN t_customer.cust_name IS '客户姓名';
COMMENT ON COLUMN t_customer.id_card_no IS '身份证号码';
COMMENT ON COLUMN t_customer.mobile IS '手机号码';
COMMENT ON COLUMN t_customer.email IS '电子邮箱';
COMMENT ON COLUMN t_customer.bank_card_no IS '银行卡号';
COMMENT ON COLUMN t_customer.password_hash IS '登录口令哈希';
COMMENT ON COLUMN t_customer.home_address IS '家庭住址';
COMMENT ON COLUMN t_customer.client_ip IS '客户端IP地址';
INSERT INTO t_customer VALUES (1, '张三', '110101199003071233', '13800000000', 'user0@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道0号', '10.0.0.1', '110101199003071234'),(2, '李四', '310104198512230820', '13800000001', 'user1@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道1号', '10.0.0.2', '110101199003071234'),(3, '王五', '110101199003071233', '13800000002', 'user2@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道2号', '10.0.0.3', '110101199003071234'),(4, '赵六', '310104198512230820', '13800000003', 'user3@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道3号', '10.0.0.4', '110101199003071234'),(5, '陈静', '110101199003071233', '13800000004', 'user4@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道4号', '10.0.0.5', '110101199003071234'),(6, '刘洋', '310104198512230820', '13800000005', 'user5@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道5号', '10.0.0.6', '110101199003071234'),(7, '张三', '110101199003071233', '13800000006', 'user6@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道6号', '10.0.0.7', '110101199003071234'),(8, '李四', '310104198512230820', '13800000007', 'user7@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道7号', '10.0.0.8', '110101199003071234'),(9, '王五', '110101199003071233', '13800000008', 'user8@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道8号', '10.0.0.9', '110101199003071234'),(10, '赵六', '310104198512230820', '13800000009', 'user9@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道9号', '10.0.0.10', '110101199003071234'),(11, '陈静', '110101199003071233', '13800000010', 'user10@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道10号', '10.0.0.11', '110101199003071234'),(12, '刘洋', '310104198512230820', '13800000011', 'user11@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道11号', '10.0.0.12', '110101199003071234'),(13, '张三', '110101199003071233', '13800000012', 'user12@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道12号', '10.0.0.13', '110101199003071234'),(14, '李四', '310104198512230820', '13800000013', 'user13@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道13号', '10.0.0.14', '110101199003071234'),(15, '王五', '110101199003071233', '13800000014', 'user14@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道14号', '10.0.0.15', '110101199003071234'),(16, '赵六', '310104198512230820', '13800000015', 'user15@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道15号', '10.0.0.16', '110101199003071234'),(17, '陈静', '110101199003071233', '13800000016', 'user16@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道16号', '10.0.0.17', '110101199003071234'),(18, '刘洋', '310104198512230820', '13800000017', 'user17@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道17号', '10.0.0.18', '110101199003071234'),(19, '张三', '110101199003071233', '13800000018', 'user18@example.com', '6222021234567894', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道18号', '10.0.0.19', '110101199003071234'),(20, '李四', '310104198512230820', '13800000019', 'user19@example.com', '4111111111111111', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', '北京市朝阳区望京街道19号', '10.0.0.20', '110101199003071234');

CREATE TABLE t_thai_kyc (
  id BIGINT PRIMARY KEY,
  full_name VARCHAR(128),
  national_id VARCHAR(13),
  phone VARCHAR(20)
);
COMMENT ON TABLE t_thai_kyc IS '泰国客户KYC';
COMMENT ON COLUMN t_thai_kyc.national_id IS '泰国身份证号';
INSERT INTO t_thai_kyc VALUES (1,'Somchai Jaidee','1100700001236','0812345678'),(2,'Somsri Rakdee','1100700001236','0898765432');

CREATE TABLE t_employee (
  id BIGINT PRIMARY KEY,
  emp_name VARCHAR(64),
  emp_mobile VARCHAR(20),
  salary NUMERIC(12,2),
  dept VARCHAR(64)
);
COMMENT ON TABLE t_employee IS '员工信息表';
COMMENT ON COLUMN t_employee.emp_name IS '员工姓名';
COMMENT ON COLUMN t_employee.emp_mobile IS '员工手机号';
COMMENT ON COLUMN t_employee.salary IS '薪资';
INSERT INTO t_employee VALUES (1,'周九','13900000001',25000.00,'研发部'),(2,'吴十','13900000002',31000.00,'风控部');

CREATE TABLE t_order (
  id BIGINT PRIMARY KEY,
  order_no VARCHAR(32),
  amount NUMERIC(12,2),
  created_at TIMESTAMP
);
COMMENT ON TABLE t_order IS '订单表（无敏感字段对照组）';
INSERT INTO t_order VALUES (1,'NO20261228001',99.50,now()),(2,'NO20261228002',1280.00,now());
