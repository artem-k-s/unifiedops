#!/bin/bash
# Installation script for AI-DevOps Agent on Linux

set -e

INSTALL_DIR="/opt/infra-agent"
BINARY_NAME="infra-agent-linux"
SERVICE_NAME="infra-agent"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

echo -e "${GREEN}🚀 Installing AI-DevOps Infrastructure Agent${NC}"

# Check if running as root
if [ "$EUID" -ne 0 ]; then 
    echo -e "${RED}❌ Please run as root (sudo)${NC}"
    exit 1
fi

# Create installation directory
echo -e "${YELLOW}📁 Creating installation directory...${NC}"
mkdir -p $INSTALL_DIR

# Copy binary
if [ ! -f "$BINARY_NAME" ]; then
    echo -e "${RED}❌ Binary not found: $BINARY_NAME${NC}"
    echo "Please run this script from the directory containing the binary"
    exit 1
fi

echo -e "${YELLOW}📦 Installing binary...${NC}"
cp $BINARY_NAME $INSTALL_DIR/
chmod +x $INSTALL_DIR/$BINARY_NAME

# Install systemd service
echo -e "${YELLOW}⚙️  Installing systemd service...${NC}"

# Prompt for Control Plane IP
read -p "Enter Control Plane IP address [localhost]: " CONTROL_PLANE_IP
CONTROL_PLANE_IP=${CONTROL_PLANE_IP:-localhost}

# Create service file
cat > /etc/systemd/system/$SERVICE_NAME.service <<EOF
[Unit]
Description=AI-DevOps Infrastructure Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
WorkingDirectory=$INSTALL_DIR
ExecStart=$INSTALL_DIR/$BINARY_NAME --grpc $CONTROL_PLANE_IP:9444 --otlp $CONTROL_PLANE_IP:4317
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

# Security hardening
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
EOF

# Reload systemd
echo -e "${YELLOW}🔄 Reloading systemd...${NC}"
systemctl daemon-reload

# Enable service
echo -e "${YELLOW}✅ Enabling service...${NC}"
systemctl enable $SERVICE_NAME

# Start service
echo -e "${YELLOW}▶️  Starting service...${NC}"
systemctl start $SERVICE_NAME

# Show status
echo ""
echo -e "${GREEN}✅ Installation complete!${NC}"
echo ""
echo -e "${YELLOW}📊 Service status:${NC}"
systemctl status $SERVICE_NAME --no-pager

echo ""
echo -e "${YELLOW}📋 Useful commands:${NC}"
echo "  View logs:        sudo journalctl -u $SERVICE_NAME -f"
echo "  Stop service:     sudo systemctl stop $SERVICE_NAME"
echo "  Start service:    sudo systemctl start $SERVICE_NAME"
echo "  Restart service:  sudo systemctl restart $SERVICE_NAME"
echo "  Service status:   sudo systemctl status $SERVICE_NAME"
echo "  Disable service:  sudo systemctl disable $SERVICE_NAME"