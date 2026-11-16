package com.example.greet;

import io.smallrye.config.ConfigMapping;

@ConfigMapping(prefix = "greeting")
public interface GreetingConfig {
  String prefix();
}
