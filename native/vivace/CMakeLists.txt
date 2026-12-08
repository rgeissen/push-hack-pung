# Vivace: a Pung-native module (docs/NATIVE-MODULES.md): the synthesis engine
# of an open-source spectral warping wavetable synthesizer (GPLv3), headless,
# behind Pung's plugin API.
# ENGINE_SOURCE: the synth's source tree (its src/ and third_party/ folders).
cmake_minimum_required(VERSION 3.15)
project(vivace CXX C)
set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)
if(NOT CMAKE_BUILD_TYPE)
    set(CMAKE_BUILD_TYPE Release)
endif()
if(NOT ENGINE_SOURCE)
    message(FATAL_ERROR "ENGINE_SOURCE is not set")
endif()
if(NOT SCHWUNG_SRC)
    message(FATAL_ERROR "SCHWUNG_SRC is not set (Schwung's src folder, for host/plugin_api_v1.h)")
endif()
find_package(Threads REQUIRED)
set(S ${ENGINE_SOURCE}/src)

# The engine as its own build does it (-Ofast: fast math, vectorised); keep
# dsp.so unloadable (no STB_GNU_UNIQUE symbols from inline statics).
add_compile_options(-O3 -ffast-math -ftree-vectorize -funroll-loops -fvisibility=hidden
                    $<$<COMPILE_LANGUAGE:CXX>:-fno-gnu-unique> -Wno-deprecated-declarations)
# (On a Mac, macos/build-pack.py, and on a PC, windows/build-pack.py, JUCE reads the system itself: its Linux
# half is for the Push alone.)
if(NOT APPLE AND NOT WIN32)
    add_compile_definitions(LINUX=1)
endif()
if(WIN32)
    # llvm-mingw's C++ library gives a header only what it names: JUCE's buffers use std::alignment_of without
    # naming <type_traits> (GNU's and Apple's headers bring it along)
    add_compile_options("$<$<COMPILE_LANGUAGE:CXX>:SHELL:-include type_traits>")
endif()
add_compile_definitions(NDEBUG=1 HEADLESS=1 NO_AUTH=1 JUCE_HEADLESS=1
    JucePlugin_Build_VST=0 JucePlugin_Build_VST3=0 JucePlugin_Build_AU=0 JucePlugin_Build_AUv3=0
    JucePlugin_Build_RTAS=0 JucePlugin_Build_AAX=0 JucePlugin_Build_Standalone=0 JucePlugin_Build_Unity=0)

# A build for an Ableton Move (-DVIVACE_MOVE=ON, move/build-vivace.sh): the same instrument within a small
# machine's means (docs/NATIVE-MODULES.md, Vivace on a Move). Three things, each a switch of its own so one
# can be measured without the others, and none of them on in any other build:
#   VIVACE_MOVE          the machine's means in dsp/vivace_plugin.cpp (MEANS): the engine's own 1x in blocks of 128
#   VIVACE_PFFFT         a vectorised FFT in place of JUCE's plain one (dsp/pffft, patches/0001)
#   VIVACE_ACTIVE_ORDER  a router runs a kept list of its processors that are on (patches/0002)
option(VIVACE_MOVE "build for an Ableton Move" OFF)
option(VIVACE_PFFFT "the vectorised FFT (pffft)" ${VIVACE_MOVE})
option(VIVACE_ACTIVE_ORDER "a router runs a kept list of its processors that are on" ${VIVACE_MOVE})
if(VIVACE_MOVE)
    add_compile_definitions(VIVACE_MOVE=1)
endif()
if(VIVACE_ACTIVE_ORDER)
    add_compile_definitions(VIVACE_ACTIVE_ORDER=1)
endif()

add_library(vivace-engine STATIC
    ${S}/unity_build/common.cpp
    ${S}/unity_build/synthesis.cpp
    dsp/JuceLibraryCode/include_juce_core.cpp
    dsp/JuceLibraryCode/include_juce_events.cpp
    dsp/JuceLibraryCode/include_juce_data_structures.cpp
    dsp/JuceLibraryCode/include_juce_audio_basics.cpp
    dsp/JuceLibraryCode/include_juce_audio_formats.cpp
    dsp/JuceLibraryCode/include_juce_dsp.cpp
    dsp/vivace_factory.cpp)
target_include_directories(vivace-engine PUBLIC
    ${CMAKE_CURRENT_SOURCE_DIR}/dsp
    ${CMAKE_CURRENT_SOURCE_DIR}/dsp/JuceLibraryCode
    ${ENGINE_SOURCE}/third_party/JUCE/modules
    ${ENGINE_SOURCE}/third_party
    ${S}/common ${S}/common/wavetable
    ${S}/synthesis/synth_engine ${S}/synthesis/effects ${S}/synthesis/filters ${S}/synthesis/framework
    ${S}/synthesis/lookups ${S}/synthesis/modulators ${S}/synthesis/modules ${S}/synthesis/producers
    ${S}/synthesis/utilities
    ${S}/interface/look_and_feel)
if(VIVACE_PFFFT)
    target_sources(vivace-engine PRIVATE dsp/pffft/pffft.c)
    target_include_directories(vivace-engine PUBLIC ${CMAKE_CURRENT_SOURCE_DIR}/dsp/pffft)
    target_compile_definitions(vivace-engine PUBLIC VIVACE_PFFFT=1)
endif()
if(APPLE)
    # JUCE's own files for a Mac are Objective-C++, and ask for the system's frameworks
    set_source_files_properties(
        dsp/JuceLibraryCode/include_juce_core.cpp dsp/JuceLibraryCode/include_juce_events.cpp
        dsp/JuceLibraryCode/include_juce_data_structures.cpp dsp/JuceLibraryCode/include_juce_audio_basics.cpp
        dsp/JuceLibraryCode/include_juce_audio_formats.cpp dsp/JuceLibraryCode/include_juce_dsp.cpp
        PROPERTIES COMPILE_FLAGS "-x objective-c++")
    target_link_libraries(vivace-engine PUBLIC Threads::Threads dl "-framework Foundation" "-framework Cocoa"
        "-framework IOKit" "-framework Security" "-framework CoreAudio" "-framework CoreMIDI"
        "-framework AudioToolbox" "-framework Accelerate" "-framework CoreFoundation")
elseif(WIN32)
    # what JUCE's own files for Windows ask of the system
    target_link_libraries(vivace-engine PUBLIC Threads::Threads winmm ws2_32 wsock32 wininet version shlwapi
        ole32 oleaut32 uuid rpcrt4 imm32 comdlg32)
else()
    target_link_libraries(vivace-engine PUBLIC Threads::Threads rt dl)
endif()

add_library(vivace-dsp SHARED dsp/vivace_plugin.cpp dsp/vivace_wavetables.cpp)
set_target_properties(vivace-dsp PROPERTIES PREFIX "" OUTPUT_NAME "dsp" SUFFIX ".so")
target_include_directories(vivace-dsp PRIVATE ${SCHWUNG_SRC} ${SCHWUNG_SRC}/host)
target_link_libraries(vivace-dsp PRIVATE vivace-engine)
target_link_options(vivace-dsp PRIVATE -Wl,--exclude-libs,ALL -static-libstdc++ -static-libgcc)

# Writes the factory sounds (dsp/vivace_factory.cpp) as preset files, at build
# time: the package's factory/ folder.
add_executable(vivace-export dsp/vivace_export.cpp dsp/vivace_wavetables.cpp dsp/vivace_wtbuild.cpp)
target_link_libraries(vivace-export PRIVATE vivace-engine)
target_link_options(vivace-export PRIVATE -static-libstdc++ -static-libgcc)

# The engine's FFT against JUCE's own (dsp/vivace_ffttest.cpp): run after a build with VIVACE_PFFFT.
add_executable(vivace-ffttest EXCLUDE_FROM_ALL dsp/vivace_ffttest.cpp)
target_link_libraries(vivace-ffttest PRIVATE vivace-engine)
target_link_options(vivace-ffttest PRIVATE -static-libstdc++ -static-libgcc)
