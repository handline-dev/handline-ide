Pod::Spec.new do |s|
  s.name           = 'HandlineLink'
  s.version        = '0.0.1'
  s.summary        = 'The Go client of Handline: joins clusters and carries messages to the master of the one shown'
  s.author         = ''
  s.homepage       = 'https://handline.dev'
  s.platforms      = { :ios => '16.4' }
  s.source         = { git: '' }
  s.static_framework = true
  s.dependency 'ExpoModulesCore'
  s.vendored_frameworks = 'Phone.xcframework'
  s.frameworks = 'Security', 'Network', 'UserNotifications', 'CryptoKit', 'Speech', 'AVFoundation', 'WebKit'
  s.source_files = '*.swift'
end
