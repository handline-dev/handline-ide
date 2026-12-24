// Turns what it holds, round and round: a still icon that stands for "working" must move like the system spinner does.
import { useEffect, type ReactNode } from 'react';
import { Animated, Easing, useAnimatedValue } from 'react-native';

export function Spinning({ children }: { children: ReactNode }) {
  const turn = useAnimatedValue(0);
  useEffect(() => {
    const loop = Animated.loop(Animated.timing(turn, { toValue: 1, duration: 900, easing: Easing.linear, useNativeDriver: true }));
    loop.start();
    return () => loop.stop();
  }, [turn]);
  const rotate = turn.interpolate({ inputRange: [0, 1], outputRange: ['0deg', '360deg'] });
  return <Animated.View style={{ alignSelf: 'center', transform: [{ rotate }] }}>{children}</Animated.View>;
}
