QT += quick qml quickcontrols2
CONFIG += c++17 release warn_on
CONFIG -= debug_and_release
TARGET = enhanced-dualsense-gui
TEMPLATE = app

SOURCES += src/main.cpp src/backend.cpp
HEADERS += src/backend.h
RESOURCES += qml.qrc

QMAKE_CXXFLAGS += -Wall -Wextra
