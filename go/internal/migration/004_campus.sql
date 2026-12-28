CREATE TABLE campuses (
    school varchar(32) NOT NULL REFERENCES schools(code),
    code varchar(32) NOT NULL,
    name text NOT NULL,
    latitude double precision NOT NULL DEFAULT 0 CHECK (latitude BETWEEN -90 AND 90),
    longitude double precision NOT NULL DEFAULT 0 CHECK (longitude BETWEEN -180 AND 180),
    radius_meters integer NOT NULL DEFAULT 0 CHECK (radius_meters>=0),
    enabled boolean NOT NULL DEFAULT true,
    PRIMARY KEY (school,code)
);
CREATE TABLE buildings (
    school varchar(32) NOT NULL,
    campus_code varchar(32) NOT NULL,
    code varchar(32) NOT NULL,
    area text NOT NULL,
    name text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    PRIMARY KEY (school,code),
    FOREIGN KEY (school,campus_code) REFERENCES campuses(school,code)
);
CREATE TABLE profiles (
    school varchar(32) NOT NULL,
    account_id bigint PRIMARY KEY,
    nickname text NOT NULL,
    avatar text NOT NULL,
    bio text NOT NULL,
    tags jsonb NOT NULL DEFAULT '[]',
    building_code varchar(32),
    FOREIGN KEY (school,account_id) REFERENCES accounts(school,id),
    FOREIGN KEY (school,building_code) REFERENCES buildings(school,code)
);

-- 仅为演示学校准备虚构校区和公共楼栋，不写入用户定位。
INSERT INTO campuses(school,code,name,latitude,longitude,radius_meters)
SELECT code,c.id,c.name,30.00,c.lng,600 FROM schools CROSS JOIN
(VALUES ('east','东校区',120.02),('west','西校区',120.00)) c(id,name,lng) WHERE code='demo';

INSERT INTO buildings(school,campus_code,code,area,name)
SELECT code,b.campus,b.id,b.area,b.name FROM schools CROSS JOIN
(VALUES ('east','east-library','教学区','图书馆'),('east','east-canteen','生活区','第一食堂'),
        ('west','west-hall','教学区','综合楼'),('west','west-canteen','生活区','第二食堂'))
b(campus,id,area,name) WHERE code='demo';
