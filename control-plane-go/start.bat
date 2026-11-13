@echo off
echo Starting Go Control Plane...

set DATABASE_URL=postgresql://aidevops:aidevops_secure_pass_change_me@localhost:5432/aidevops
set REDIS_URL=redis://:redis_secure_pass_change_me@localhost:6379/0
set HTTP_PORT=8444
set GRPC_PORT=9444
set JWT_SECRET=change_this_secret_key_in_production

bin\control-plane.exe
